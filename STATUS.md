# STATUS

仓库当前快照，供 Agent 与协作者快速了解现状。快照有时效，以最新提交为准。

> 快照日期：2026-11-05
> 最新 commit：b1eb417

## 仓库形态

飞书适配的可部署应用，挂在适配仓 `quanttide-feishu/apps/` 下。一个 Rust crate、一个 Go provider、一个 Flutter 应用，外加一份阿里云 IaC：

| 路径 | 说明 |
|------|------|
| `src/cli/` | 命令行工具（Rust，crate `qtcloud-feishu-cli`，命令 `qtcloud-feishu`） |
| `src/provider/` | provider（Go，module `qtcloud-feishu-provider`）：消息镜像的 HTTP 读写层，存储后端本地 `messages/` 或 OSS 桶 |
| `src/studio/` | 工作台（Flutter，web 静态产物） |
| `manifests/terraform/` | 阿里云 IaC：provider 消息镜像桶 `qtcloud-feishu-provider`（私有，状态在 `quanttide-terraform-state/qtcloud-feishu/terraform.tfstate`，key 惯例 `<app>/terraform.tfstate`） |

## provider 进度

骨架与文档已落地（2026-11-05，结构对齐 qtclass provider）；存储后端可选 OSS（2026-12-04，对齐 qtcloud-course provider 惯例，除官方 OSS SDK 外零第三方依赖）：

| 路径 | 职责 |
|------|------|
| `cmd/server/main.go` | 启动与路由：`GET /messages`、`GET /messages/{message_id}`、`POST /messages`、`GET /healthz` |
| `internal/store/` | `Backend` 接口两后端（本地文件 / OSS）：`messages/<message_id>.json` 一消息一对象 + `index.json` 摘要表，按 `message_id` 覆盖 |
| `internal/handler/` | HTTP：过滤参数、状态码、统一 `{"error":…}` 形态 |
| `internal/config/` | 环境变量（`LISTEN_ADDR` / `MIRROR_DIR` / `XDG_DATA_HOME` / `QTCLOUD_FEISHU_STORE` / `QTCLOUD_OSS_*`），XDG 规则同 `src/cli/src/paths.rs` |

- 定位：存储后端二选一——本地 `messages/`（缺省）或 OSS 桶 `qtcloud-feishu-provider`（`QTCLOUD_FEISHU_STORE=oss`）；不调 lark-cli、无独立存储；**CLI 已接通**（2026-12-04，`import` 设 `QTCLOUD_PROVIDER_URL` 同批推送）；取数与加工归 CLI，服务归 provider
- 真群验证（2026-12-04）：7 个班级群 1633 条消息经 CLI → provider → OSS 桶（1634 对象），列表与单条回读均通
- 文档三件套按 qtclass 惯例：`docs/user-guide/provider.md`、`docs/dev-guide/provider.md`、`docs/api-references/provider.md`
- 已知边界：无认证（只监听本机/内网）、`create_time` 分钟精度翻页有重复/漏、按发送人只匹配名字——取舍见 dev-guide
- 验证：`gofmt -l .` / `go vet ./...` / `go test ./...`（19 项）

## Studio 进度

起点页待确认队列已接真数据（2026-10-29，`lib/services/draft_source.dart` 直读 CLI 的 XDG 落盘；数据源 2026-11-05 起为 `drafts/` 记录，原 `raw/mail/draft-create/` 信封废除）：三种状态文案分开，字段缺失原样报出；按钮仍禁用（确认写回是阶段三）。

- 定位：与 CLI 共用同一套文件契约（资源登记、流程定义、落盘、游标），CLI 执行落盘、Studio 看与确认；不实现第二套飞书调用
- 数据通路：桌面形态直读；web 读不了本地目录，上云时换服务封装（`DraftSource` 形状不变）
- 后续界面方向：流程看板（推格状态）、能力目录（从登记生成表单）；顺序以 [src/studio/ROADMAP.md](src/studio/ROADMAP.md) 为准
- 验证：`flutter analyze` / `flutter test` / `flutter build web --release --base-href /`

## CLI 进度

**命令面起步**：`main.rs` 只有 `import` 一个子命令——入参是 lark-cli 原始输出（文件 / 目录 / 标准输入），加工后落本地 `messages/` 缓存；不调 lark-cli；**已连 provider**（2026-12-04）：设 `QTCLOUD_PROVIDER_URL` 时同批 `POST /messages` 推送，失败报错不装成功。其余子命令等形状定形再接。

**原始响应禁止落盘**（2026-11-05 破坏性更新，`raw/` 页式留档废除）：lark-cli 原始结构只在内存里过一遍，解信封、按主键实体化、补 `_sync` 后才落盘——消息进 `messages/`（与 provider 同构）、草稿进 `drafts/`（Studio 改读它）、附件进 `attachments/`；没有本地消费者的动作只进内存与操作日志。

### 骨架（已成形）

基础单元 + 串联器 + 执行器：

| 模块 | 职责 |
|------|------|
| `src/resources/` | 基础单元：六资源十六个动作，登记即契约，按飞书资源分文件（action/base/doc/im/mail/task/vc） |
| `engine.rs` | 串联器：读定义，把定义展开成一串基础单元的活动 |
| `flow.rs` | 执行器：读流程与定义推格（检查成立才推、动作先做失败不挪格） |
| `store.rs` | 落盘契约：`messages/` + `drafts/` + `attachments/` + `cursor/`（只存加工后的数据） |
| `paths.rs` | 本机路径：按 XDG 基目录规范取 data / state / config / cache |
| `backend.rs` | 后端：拼 argv、跑 lark-cli、解信封、加工后落缓存（原始响应不留盘） |
| `import.rs` | 导入：lark-cli 原始结构 → 加工 → 本地 `messages/` 缓存 |

- 测试全在 `tests/`（含假 lark-cli 与夹具），测试自写临时目录；`src/` 只放实现
- 示例：`examples/qtrecurit.rs` + `examples/pipelines/send-invite-email.yaml`（招聘邀约流程，入口用群邀请链接）

### 下一步：qtcloud-connect 飞书功能迁入

实施顺序与阶段判据以 [src/cli/ROADMAP.md](src/cli/ROADMAP.md) 为准（2026-10-29 起）；本节只留概要。方案原文在 `src/cli/docs/dev-guide/`（总览 index + 五篇功能文档），目标是承接 qtcloud-connect 的平台层能力，长在现有骨架上，不出现第二套命令行实现：

1. 补平台动作：扩 `im_messages_search` 的 `query`，新增 `im_chat_search`、`contact_search_user`、`im_messages_send`——资源从六个变七个；动作已从十四个到十六个（邮件发送通道迁入时新增草稿两动作），补完平台动作后到十九个
2. 聊天记录搜索（im-search）
3. 群通知（im-notice）：依赖群搜索、人员搜索、消息发送
4. 邮件投递统计（mail-report）：拉取迁入，分类与报告留领域层
5. ~~邮件发送通道（mail-send）~~ **已迁入**（2026-10-29）：库能力（`mail_draft_create` / `mail_draft_send` 两动作，`logged` 操作日志，三十秒超时，`plan` dry-run）+ 草稿确认闭环（执行器产物与确认机制，见 [ROADMAP.md](ROADMAP.md) 阶段二）。遗留：确认只有库入口，命令面与 Studio 按钮未接
6. 聊天知识提取（im-extract）：只交付输入侧字段契约，模型与提示词不进本仓

迁移原则见 dev-guide 总览：适配层只做去平台化不做领域化、流程是数据、写回人工确认、命令面仍不定义。

### 验收命令

```bash
cd src/cli
cargo fmt --check
cargo test --locked
cargo clippy --locked -- -A warnings
```
