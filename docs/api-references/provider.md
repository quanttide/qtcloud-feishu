# Provider API 参考

qtcloud-feishu provider 的 HTTP 接口清单。本服务把飞书消息镜像通过 HTTP 读写出来：存储后端二选一——本地 `messages/` 目录（缺省）或 OSS 桶（`QTCLOUD_FEISHU_STORE=oss`）；数据经 `POST /messages` 上传（CLI 设 `QTCLOUD_PROVIDER_URL` 后由 `import` 同批推送，或手工补录）。本服务不调 `lark-cli`、不调飞书 API，无独立存储。

实现位于 `src/provider`，路由组装见 `cmd/server/main.go`；设计决策见 [dev-guide/provider.md](../dev-guide/provider.md)；使用说明见 [user-guide/provider.md](../user-guide/provider.md)。

## 通用约定

- 请求与响应均为 JSON；错误响应统一为 `{"error":"..."}`；
- 状态码：200 成功、400 参数非法或该批一条未写入、404 消息不存在、500 落盘失败；
- 认证：**当前不做认证**，服务读写本机镜像目录，默认只监听本机/内网，对外暴露前需另加认证；
- 时间字段一律飞书原格式字符串 `YYYY-MM-DD HH:MM`（分钟精度），排序与过滤直接按字符串比较，不解析成时间戳；
- 列表只回摘要，全量字段走单条接口；写入只有上传一个口，拉取归 CLI。

## 列表

```http
GET /messages
```

按条件取摘要，`create_time` 升序（同分按 `message_id`）：

| 参数 | 必填 | 说明 |
|------|------|------|
| `chat_id` | 否 | 只看某群，精确匹配 |
| `sender` | 否 | 只看某人，按发送人名字匹配（索引只存名字） |
| `after` | 否 | `create_time` 开区间下界，如 `2026-11-02 20:27` |
| `before` | 否 | `create_time` 开区间上界 |
| `limit` | 否 | 默认 100，上限 500，超出按 500 截断；非整数回 400 |

```http
GET /messages?chat_id=oc_e1418c5ef1882557643b74bd5b964abf&after=2026-11-02 20:27&limit=50
```

```json
{
  "items": [
    {
      "message_id": "om_x100b61bc570f50a8ce1313849700ddc",
      "chat_id": "oc_e1418c5ef1882557643b74bd5b964abf",
      "chat_name": "量潮科技",
      "sender": "张果",
      "create_time": "2026-11-02 20:27",
      "msg_type": "text",
      "deleted": false
    }
  ]
}
```

字段说明（即 `index.json` 的一行）：

- `message_id`：消息 ID，单条接口的路径参数，也是存储文件名；
- `chat_id` / `chat_name`：会话 ID 与名称（单聊为对方名字）；
- `sender`：发送人名字（对象取 `name`，字符串原样）；
- `create_time`：发送时间，飞书原格式，翻页的 `after`/`before` 用它；
- `msg_type`：消息类型（`text` / `post` / `image` / `interactive` …）；
- `deleted`：`true` 表示已撤回。

空镜像返回 `200 {"items":[]}`，不是错误。翻页没有 `next_cursor`：把上一页最后一条的 `create_time` 当 `after` 再发一次。

## 单条

```http
GET /messages/{message_id}
```

返回镜像里那份完整对象——lark-cli 输出的字段原样保留（`content`、`sender`、`mentions`、`update_time` 等），外加写入记账 `_sync`：

```json
{
  "message_id": "om_x100b61bc570f50a8ce1313849700ddc",
  "chat_id": "oc_e1418c5ef1882557643b74bd5b964abf",
  "chat_name": "量潮科技",
  "content": "@林莉婷 周会审议11月招聘公告，放在草稿里给我审核以后发布。",
  "create_time": "2026-11-02 20:27",
  "update_time": "2026-11-02 20:27",
  "msg_type": "text",
  "sender": {
    "id": "ou_5ed030d0da3f2fdac141a3822ef4cfa3",
    "id_type": "open_id",
    "name": "张果",
    "sender_type": "user"
  },
  "mentions": [
    { "id": "ou_a62ca81a5e83eee137d418703f76cca6", "key": "@_user_1", "name": "林莉婷" }
  ],
  "deleted": false,
  "_sync": { "at": "2026-11-05T19:26:08+08:00", "from": "provider api" }
}
```

- `_sync.from`：这次写入的来源——`provider api` 是本服务上传；`im_messages_search`、`import` 是 CLI 写它本地缓存时的来路（那份缓存与本服务同构）；后写的覆盖先写的；
- 不存在回 `404 {"error":"not found"}`；`message_id` 带路径分隔符回 `400`。

## 上传

```http
POST /messages
```

按 `message_id` 覆盖上传一条或一批。请求体：

```json
{
  "messages": [
    {
      "message_id": "om_x100b61bc570f50a8ce1313849700ddc",
      "chat_id": "oc_e1418c5ef1882557643b74bd5b964abf",
      "content": "周会审议11月招聘公告",
      "create_time": "2026-11-02 20:27",
      "msg_type": "text",
      "sender": { "id": "ou_5ed030d0da3f2fdac141a3822ef4cfa3", "name": "张果" }
    }
  ]
}
```

处理规则：

1. **必填**：只有 `message_id` 必填且不能带路径分隔符（`.` / `..` / `/`），缺了那条拒收进 `errors`；其余字段原样保存，索引摘要从对象里取（缺就留空）；
2. **覆盖**：同 `message_id` 重复上传覆盖同一个文件，索引按 id 去重，不产生副本；
3. **逐条独立**：一条失败不影响同批其他条；写文件成功才进索引，索引在整批写完后落盘一次；
4. **记账**：每条写入时刷新 `_sync` 为 `{at, from:"provider api"}`。

响应：

```json
{ "written": 1, "skipped": 1, "errors": [ { "index": 1, "error": "缺 message_id" } ] }
```

| 状态码 | 条件 |
|--------|------|
| 200 | 至少写入一条（`errors` 里可能有被拒的条目） |
| 400 | 请求体不是 `{"messages":[…]}`、`messages` 为空、或该批一条都没写进去 |
| 500 | 文件已写入但 `index.json` 写入失败（响应说明重传同一批可补齐） |

## 辅助接口

```http
GET /healthz    # 健康检查，返回纯文本 ok
```
