# CHANGELOG

## [Unreleased]

### Added

- 新增 `src/provider`（Go，零第三方依赖，结构对齐 qtclass provider）：本地消息镜像的 HTTP 读写层——
  `GET /messages`（`chat_id` / `sender` / `after` / `before` / `limit` 过滤，`create_time` 升序，无 `next_cursor`，
  翻页用 `after`）、`GET /messages/{message_id}`（单条完整对象）、`POST /messages`（按 `message_id` 覆盖上传，
  逐条独立计数 `written` / `skipped` / `errors`）、`GET /healthz`；读写本地 `messages/` 目录，
  不调 lark-cli、无独立存储；配置与 `src/cli/src/paths.rs` 同一套 XDG 规则（`MIRROR_DIR` 可直指镜像根）
- 三份文档按 qtclass 惯例落位：`docs/user-guide/provider.md`（启动、数据来源、三接口实例、翻页与排查）、
  `docs/dev-guide/provider.md`（分工边界、存储格式、翻页取舍、写入规则、代码结构与待定项）、
  `docs/api-references/provider.md`（通用约定与逐接口清单）
- 测试 16 项（13 个测试函数）：store（落盘、幂等覆盖、拒绝路径穿越 id、过滤排序截断、空目录、原样字节）、
  handler（上传-列表-单条链路、404 形态、四类 400、部分成功计数、limit 校验、空数组）、main（路由表）

### Changed

- 三份文档的数据来源表述更新（2026-11-05）：CLI **暂不连 provider**（两边结构同构、各存各的，连接后置），
  本服务的数据入口只有 `POST /messages`；原始响应禁止落盘的口径同步进 dev-guide 分工边界
