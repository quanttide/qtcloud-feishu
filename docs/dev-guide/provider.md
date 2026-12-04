# qtcloud-feishu provider 设计

职责一句话：**飞书消息镜像的 HTTP 读写层**。不调 `lark-cli`、不调飞书 API、不建第二套存储——存储后端二选一：本地 `messages/` 目录（缺省）或 OSS 桶 `qtcloud-feishu-provider`（`QTCLOUD_FEISHU_STORE=oss`，对齐 qtcloud-course provider 惯例）；CLI 设 `QTCLOUD_PROVIDER_URL` 后经 `POST /messages` 推送，两边已接通（2026-12-04）。

结构对齐 qtclass provider（`cmd/server` + `internal/*`，Go 标准库 `net/http` 方法路由）；OSS 后端用官方 `aliyun-oss-go-sdk`（对齐 qtcloud-course provider），除它之外零第三方依赖。

## 1. 分工边界

```text
qtcloud-feishu CLI（Rust）        qtcloud-feishu provider（Go）
  lark-cli 原始输出 → 加工           读存储 → HTTP
          → messages/ 缓存   结构同构   POST /messages → 消息对象
          └─ QTCLOUD_PROVIDER_URL 推送（已接通，2026-12-04）
             存储后端：本地 messages/ 或 OSS 桶（QTCLOUD_FEISHU_STORE）
```

- **取数与加工归 CLI**：调 `lark-cli`、翻页、游标、解信封落 `messages/` 都是 `store.rs` 的事；
  **原始响应禁止落盘**，provider 不发起拉取；
- **服务归 provider**：过滤、翻页、上传是 HTTP 的事，CLI 不提供 HTTP；
- 两边**结构同构**（同一套 `messages/<message_id>.json` + `index.json` 规则）；CLI 设了
  `QTCLOUD_PROVIDER_URL` 时 `import` 同批推送（失败报错，存下来以 provider 收到为准）。

## 2. 存储格式

存储后端（`QTCLOUD_FEISHU_STORE`）：`file`（缺省）读写本地 `messages/` 目录；`oss` 读写
`QTCLOUD_OSS_BUCKET` 桶，对象 key 与本地文件路径一一对应（`<message_id>.json` + `index.json`，
桶内平铺，对齐 qtcloud-course provider）。两种后端同一套 `Backend` 接口（`internal/store/backend.go`）。

```text
messages/（或桶内同名对象）
  om_x100b61bc570f50a8ce1313849700ddc.json   # 一个消息一个文件，文件名 = message_id
  index.json                                  # 摘要表，按 create_time 升序
```

单条对象 = lark-cli 返回的那条消息**原样保存**（实测 `im +messages-search --format json` 的输出），只加 `_sync` 记写入来源：

```json
{
  "message_id": "om_x100b61bc570f50a8ce1313849700ddc",
  "chat_id": "oc_e1418c5ef1882557643b74bd5b964abf",
  "chat_name": "量潮科技",
  "content": "@林莉婷 周会审议11月招聘公告…",
  "create_time": "2026-11-02 20:27",
  "msg_type": "text",
  "sender": { "id": "ou_5ed0…", "name": "张果", "sender_type": "user" },
  "mentions": [],
  "deleted": false,
  "_sync": { "at": "2026-11-05T19:26:08+08:00", "from": "provider api" }
}
```

`index.json` 一行摘要（`internal/store.Summary`）：

```json
[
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
```

四条规矩：

1. **文件名只用 `message_id`**——日期、群名、人名都是字段不是路径，改名不搬文件，路径天然幂等（重复上传覆盖同一文件）；
2. **字段原样**：不改名、不转时间格式。`create_time` 是飞书原格式 `"YYYY-MM-DD HH:MM"`（分钟精度），字典序即时间序，排序与过滤都直接比字符串，不解析；
3. **文件是事实源，索引是派生数据**：索引坏了按文件重建，反过来不行——所以写入顺序是先写文件、后写索引；
4. **`_sync` 是唯一的非飞书字段**：记这次写入的时间与来源（`provider api` / 拉取动作名），最后写的赢。

## 3. 排序与翻页的取舍

列表没有 `next_cursor`，翻页用 `after`（`create_time` 开区间）。取舍：

- `create_time` 只有分钟精度，同一分钟多条时，按 `after` 翻页会重复或漏掉边界上的消息；
- 换秒级游标要引入 cursor 文件与「整段拉完才推进」的断点协议，聊天记录列表用不着那个精度；
- 结论：接受分钟级边界的重复/漏，`limit` 上限 500，真要全量就一次拉完。等真有人抱怨再加游标，不预先建设。

## 4. 写入规则

- **主键覆盖**：`message_id` 是唯一主键，重复上传 = 同一文件覆盖 + 索引同 id 去重；
- **逐条独立**：一条被拒（缺 `message_id`、带路径分隔符、不是 JSON 对象）只记进 `errors`，不影响同批其他条；一条都没写进去整批回 `400`；
- **原子写**：临时文件 + `rename`，读者要么看到旧版本要么看到新版本；
- **进程内互斥**：`Store` 带 mutex，索引的读-改-写不被本进程的并发请求打断；
- **跨进程是已知边界**：CLI 拉取器与 provider 同时写同一目录时，靠 rename 保证单文件完整，索引可能短暂落后一个批次——下一次写入会读盘重排，不损坏。

索引写失败时报 `500` 并说明「文件已写入，重传同一批可补齐」，不假装成功——这与 CLI「写失败不静默」是同一条口径。

## 5. 代码结构

```text
src/provider/
├── cmd/server/main.go            # 启动 + 路由（GET /messages、GET /messages/{id}、POST /messages、GET /healthz）；按 QTCLOUD_FEISHU_STORE 选后端
├── internal/config/config.go     # 环境变量：LISTEN_ADDR、MIRROR_DIR、XDG_DATA_HOME、QTCLOUD_FEISHU_STORE、QTCLOUD_OSS_*
├── internal/store/backend.go     # Backend 接口 + 本地文件后端（key 即路径，写临时文件 rename）
├── internal/store/oss.go         # OSS 后端（官方 SDK，404 → ErrNotFound，QTCLOUD_OSS_* 注入）
├── internal/store/messages.go    # 消息层：单条对象、index.json、过滤排序、upsert（介质无关）
└── internal/handler/messages.go  # HTTP：参数校验、状态码、统一 {"error":…} 形态
```

- 路由登记即契约：加接口只改 `main.go` 的 `buildRouter` 与 handler；
- `store` 不 import `net/http`，handler 不碰路径拼接——目录与对象 key 规则只有 `config` 与 `store` 知道；
- 测试在各包 `_test.go`：store 测落盘与索引（含 OSS 后端走 mock OSS 服务）、handler 测状态码与计数、main 测路由表。

## 6. 配置规则

与 CLI `paths.rs` 同一套：变量没设或为空用缺省；给了相对路径当没设（规范要求绝对路径）；`HOME` 也没有就启动即报错，不猜。区别只在多一个 `MIRROR_DIR` 直接指定镜像根（部署环境没有 HOME 时用）。

存储后端选择：`QTCLOUD_FEISHU_STORE=oss` 时改读 `QTCLOUD_OSS_ENDPOINT` / `QTCLOUD_OSS_BUCKET` /
`QTCLOUD_OSS_ACCESS_KEY_ID` / `QTCLOUD_OSS_ACCESS_KEY_SECRET`（四个变量与 qtcloud-course、qtcloud-crowd
共用同一套名字）；缺省 `file` 走本地目录，`MIRROR_DIR` 规则照旧。

## 7. 待定

- **认证**：当前无认证，靠「只监听本机/内网」；要对外暴露需加 Bearer 校验（qtcloud-auth 签发），等真有部署形态再接，不预先建设；
- **删除接口**：镜像的删除语义是 CLI 对账写墓碑，不从 HTTP 暴露删除；
- **按发送人 id 过滤**：索引只存发送人名字，按名字匹配；要精确 id 匹配得给索引加 `sender_id`，等有需求再加。

## 8. 验收

```bash
cd src/provider
gofmt -l .
go vet ./...
go test ./...
```

三项全绿即过；`cmd/server` 的冒烟另见 CHANGELOG 记录。
