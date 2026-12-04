# CHANGELOG

## [Unreleased]

### Added

- 分配 provider 对象存储桶 `qtcloud-feishu-provider`（2026-12-04，按惯例：杭州、Standard、私有，标签
  `App` / `Environment=prod`，对齐 `qtcloud-course-provider` 一系）；`apps/qtcloud-feishu/manifests/terraform/`
  按 course 惯例声明该桶，远程状态进 `quanttide-terraform-state/qtcloud-feishu/terraform.tfstate`（key 惯例 `<app>/terraform.tfstate`，与 auth/course 一系一致），
  import 已有桶后 plan 零差异
- provider 存储后端可选 OSS（2026-12-04，对齐 qtcloud-course provider 惯例）：`Backend` 接口
  （本地文件缺省 / OSS），`QTCLOUD_FEISHU_STORE=oss` 切换、`QTCLOUD_OSS_*` 连接；
  测试 16 个测试函数全绿
- CLI `import` 接通 provider（2026-12-04）：设 `QTCLOUD_PROVIDER_URL` 时同批 `POST /messages` 推送，
  失败报错不装成功；真群验证 7 个班级群 1633 条消息经 CLI → provider → OSS 桶（1634 对象）
- CLI 新增 `import` 子命令（命令面第一个）：lark-cli 原始输出（文件 / 目录 / 标准输入）→ 加工 → 本地 `messages/` 缓存；不调 lark-cli（接通 provider 见上）
- **破坏性更新：禁止存任何 lark-cli 原始格式数据**——CLI 不再写 `raw/` 原样页，解信封、按主键实体化、补 `_sync` 后才落盘：消息进 `messages/<message_id>.json` + `index.json`（与 provider 同构）、草稿进 `drafts/<draft_id>.json`、附件进 `attachments/`；没有本地消费者的动作只进内存与操作日志
- Studio 待确认队列改读 `drafts/` 记录（原 `raw/mail/draft-create/` 信封废除），文案「信封」→「记录」；`flutter analyze` / `flutter test` 全绿
- 新增 `src/provider`（Go）：本地消息镜像的 HTTP 读写层——`GET /messages` 摘要列表、`GET /messages/{message_id}` 单条、`POST /messages` 按 `message_id` 覆盖上传、`GET /healthz`；与 CLI 共用同一个 `messages/` 落盘目录，不调 lark-cli、无独立存储；三份文档按 qtclass 惯例落位 `docs/{user-guide,dev-guide,api-references}/provider.md`，详见 `src/provider/CHANGELOG.md`
- 新增草稿确认闭环（CLI ROADMAP 阶段二）：`flow::Entry` 加 `artifacts` 产物表与 `confirmed` 确认日期（旧 state 文件兼容）；迁移检查加 `已确认`；确认入口唯一 `flow::confirm`，重复确认报错；测试流程跑通「起草→停格→确认→发草稿」
- CLI 迁入邮件发送通道（qtcloud-connect 迁入方案第 5 步的库能力）：新增 `mail_draft_create` / `mail_draft_send` 两个动作，`mail_send` 与起草均支持 `body_file`；动作共十六个
- `Backend` 加操作日志：写动作成功后往 `<state>/qtcloud-feishu/ops.jsonl` 追加一条（只记元数据，正文类参数排除；写失败报错并给出待补记条目，失败动作不写日志）
- `Backend` 加超时（缺省三十秒，`LARK_CLI_TIMEOUT` 可覆盖）与 `plan`（dry-run：只拼命令行，不跑子进程、不落盘、不写日志）
- 新增 `src/cli`：Rust CLI 骨架（命令 `qtcloud-feishu`，clap 解析）
- `src/cli` 按「基础单元 + 串联器 + 执行器」落地三个子命令：`units` / `unit`、`definitions` / `define`、
  `flow status` / `flow run`；流程与定义是外部 YAML 配置，落盘契约与实验室一致

## [studio/0.0.1] - 2026-10-29

Studio 首个版本：待确认队列可看到 CLI 落盘的真草稿（桌面形态直读本机 XDG 目录）。

### Added

- 新增 `src/studio`：Flutter 工作台骨架（惯例同 qtcloud-connect），与 CLI 共用文件契约；起点页为待确认队列
- 待确认队列接真数据（Studio ROADMAP 阶段二）：`DraftSource` 直读 CLI 的 XDG 落盘（state + 信封 + ops.jsonl 兑底），三种状态文案分开，字段缺失与读取问题原样报出；web 读不了本地目录时按「没接上」呈现
- 新增 CLI 与 Studio 两份 ROADMAP（`src/<端>/ROADMAP.md`，与 README 并列），含带日期的设计偏差反思

### Fixed

- 有问题时横幅提示、不再顶掉草稿列表

## [0.0.1] - 2026-10-11

初始版本。
