# qtcloud-feishu provider 使用文档

一句话：把飞书消息镜像通过 HTTP 读出来的服务。存储后端二选一——本地 `messages/` 目录（缺省）或 OSS 桶 `qtcloud-feishu-provider`（`QTCLOUD_FEISHU_STORE=oss`）；数据由 `qtcloud-feishu import` 设 `QTCLOUD_PROVIDER_URL` 后推送，或用 `POST /messages` 手工补录；本服务不调 `lark-cli`、不调飞书 API、无独立存储。

接口清单见 [api-references/provider.md](../api-references/provider.md)，设计决策见 [dev-guide/provider.md](../dev-guide/provider.md)。

## 1. 启动

```bash
cd src/provider
go run ./cmd/server
```

默认监听 `:8080`，缺省读 `~/.local/share/qtcloud-feishu/messages/`；`QTCLOUD_FEISHU_STORE=oss` 时改读 OSS 桶。启动日志会打印实际后端：

```text
qtcloud-feishu-provider listening on :8080 (store=file, messages=/home/you/.local/share/qtcloud-feishu/messages)
qtcloud-feishu-provider listening on :8080 (store=oss, messages=oss://qtcloud-feishu-provider)
```

环境变量：

| 变量 | 作用 | 缺省 |
|------|------|------|
| `LISTEN_ADDR` | 监听地址 | `:8080` |
| `MIRROR_DIR` | 镜像根（内含 `messages/`），须绝对路径 | 见下 |
| `XDG_DATA_HOME` | 数据根，须绝对路径 | `$HOME/.local/share` |
| `QTCLOUD_FEISHU_STORE` | 存储后端：`file`（本地）| `oss`（OSS 桶）| `file` |
| `QTCLOUD_OSS_ENDPOINT` | OSS Endpoint，如 `oss-cn-hangzhou.aliyuncs.com` | 无（`oss` 时必填） |
| `QTCLOUD_OSS_BUCKET` | 消息镜像桶 | 无（`oss` 时必填） |
| `QTCLOUD_OSS_ACCESS_KEY_ID` | 访问 OSS 的 AK | 无（`oss` 时必填） |
| `QTCLOUD_OSS_ACCESS_KEY_SECRET` | 访问 OSS 的 SK | 无（`oss` 时必填） |

`QTCLOUD_OSS_*` 四个与 qtcloud-course、qtcloud-crowd provider 共用同一套名字。

两个都没给时目录是 `$XDG_DATA_HOME/qtcloud-feishu/messages`（或 `$HOME/.local/share/qtcloud-feishu/messages`）。规则与 CLI 的 `paths.rs` 一致：相对路径当没设，`HOME` 也没有就启动即报错。

## 2. 数据从哪来

数据入口（2026-12-04 起 CLI 已接通本服务）：

1. **CLI 推送**：`QTCLOUD_PROVIDER_URL=http://127.0.0.1:8080 qtcloud-feishu import`——
   `import` 加工完本地缓存后同批 `POST /messages` 推上来（按 `message_id` 覆盖），
   推送失败报错不装成功，存下来以 provider 收到为准；
2. **上传**：`POST /messages`，手工或由别的系统把消息补录进来。

新装好、还没导过数据时，`GET /messages` 返回空列表，不是错误。

## 3. 三个接口

### 3.1 列表

```bash
curl "localhost:8080/messages?chat_id=oc_e1418c5ef1882557643b74bd5b964abf&limit=50"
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

参数（全部可选）：

| 参数 | 作用 |
|------|------|
| `chat_id` | 只看某群，精确匹配 |
| `sender` | 只看某人，按发送人**名字**匹配（索引只存名字） |
| `after` / `before` | 按 `create_time` 开区间裁剪，格式 `2026-11-02 20:27` |
| `limit` | 默认 100，上限 500，超出按 500 截断 |

结果按 `create_time` 升序。要 `content` 等全量字段走单条接口。

### 3.2 单条

```bash
curl "localhost:8080/messages/om_x100b61bc570f50a8ce1313849700ddc"
```

返回镜像里那份完整对象（lark-cli 的字段原样，外加 `_sync` 写入记账），不存在回 `404 {"error":"not found"}`。

### 3.3 上传

```bash
curl -X POST localhost:8080/messages -d '{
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
}'
```

```json
{ "written": 1, "skipped": 0, "errors": [] }
```

- `message_id` 必填，缺了那条拒收（进 `errors`），**不影响同批其他条**；
- 同 `message_id` 重复上传 = 覆盖同一个文件，索引按 id 去重，不产生副本；
- 一条都没写进去时回 `400`，部分成功回 `200`。

## 4. 翻页怎么翻

列表接口没有 `next_cursor`。往后翻就把上一页最后一条的 `create_time` 当 `after` 再发一次：

```bash
curl "localhost:8080/messages?after=2026-11-02+20:27&limit=100"
```

`create_time` 是分钟精度（`2026-11-02 20:27`），同一分钟内的消息翻页时可能重复或漏一条——聊天记录场景可接受；要精确逐条遍历就调大 `limit` 一次拉完。

## 5. 排查

| 现象 | 原因与处理 |
|------|-----------|
| 列表一直为空 | 看启动日志里的 `messages=` 目录对不对；没拉过数据就先跑 CLI 拉取或上传一批 |
| `404` | 该 `message_id` 不在镜像里，先查列表有没有 |
| `400` + `errors` | 逐条看 `errors[].error`，多为缺 `message_id` |
| `500` 提示 index 写入失败 | 文件已写入，索引没跟上：把同一批重新 `POST` 一次即可补齐 |
| 端口冲突 | `LISTEN_ADDR=:9000` 换端口 |

## 6. 边界

- 本服务**不做认证**，默认只监听本机/内网；对外暴露前要另加认证（见 dev-guide 待定项）；
- 数据新不新取决于最后一次上传，服务本身不主动取数；
- 只有 `GET` 与 `POST /messages`，没有删除接口——要清数据直接删本地目录（缓存可重建），不从 HTTP 这边删。
