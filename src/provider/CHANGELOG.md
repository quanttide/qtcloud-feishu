# CHANGELOG

## [Unreleased]

### Added

- 新增 `src/provider`（Go，结构对齐 qtclass provider；除 OSS 后端的官方 `aliyun-oss-go-sdk` 外零第三方依赖）：
  飞书消息镜像的 HTTP 读写层——
  `GET /messages`（`chat_id` / `sender` / `after` / `before` / `limit` 过滤，`create_time` 升序，无 `next_cursor`，
  翻页用 `after`）、`GET /messages/{message_id}`（单条完整对象）、`POST /messages`（按 `message_id` 覆盖上传，
  逐条独立计数 `written` / `skipped` / `errors`）、`GET /healthz`；存储后端二选一：本地 `messages/` 目录（缺省）
  或 OSS 桶（`QTCLOUD_FEISHU_STORE=oss`，对象 key 与本地文件路径一一对应，对齐 qtcloud-course provider 惯例），
  连接参数 `QTCLOUD_OSS_ENDPOINT` / `QTCLOUD_OSS_BUCKET` / `QTCLOUD_OSS_ACCESS_KEY_ID` /
  `QTCLOUD_OSS_ACCESS_KEY_SECRET`（与 course、crowd 共用一套名字）；不调 lark-cli、无独立存储；
  配置与 `src/cli/src/paths.rs` 同一套 XDG 规则（`MIRROR_DIR` 可直指镜像根）
- 三份文档按 qtclass 惯例落位：`docs/user-guide/provider.md`（启动、数据来源、三接口实例、翻页与排查）、
  `docs/dev-guide/provider.md`（分工边界、存储格式、翻页取舍、写入规则、代码结构与待定项）、
  `docs/api-references/provider.md`（通用约定与逐接口清单）
- 测试 16 个测试函数全绿：store（落盘、幂等覆盖、拒绝路径穿越 id、过滤排序截断、空目录、原样字节、
  OSS 后端 Put/Get 往返与 404 → ErrNotFound、消息层跨后端一致）、
  handler（上传-列表-单条链路、404 形态、四类 400、部分成功计数、limit 校验、空数组）、main（路由表）
- 真群端到端验证（2026-12-04）：7 个班级群 1633 条消息经 CLI → provider → OSS 桶
  `qtcloud-feishu-provider`（1634 对象），列表与单条回读均通，`_sync.from` 记账为 `provider api`

### Changed

- 数据来源表述更新（2026-12-04）：CLI 已接通——`import` 设 `QTCLOUD_PROVIDER_URL` 后同批
  `POST /messages` 推送（失败报错不装成功）；原始响应禁止落盘的口径同步进 dev-guide 分工边界
