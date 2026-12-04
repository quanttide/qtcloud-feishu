# CHANGELOG

## [Unreleased]

### Added

- CLI 新增 `import` 子命令（命令面第一个）：入参是 lark-cli 原始输出（信封页 / 消息数组 / 单条，
  文件、目录或标准输入），加工后落本地 `messages/`；不调 lark-cli
- `import` 推 provider（2026-12-04）：设 `QTCLOUD_PROVIDER_URL` 时，加工完本地缓存后同批
  `POST /messages` 推送（按 `message_id` 覆盖，500 条/批，只推带主键的条目）；连不上、非 2xx、
  逐条拒收都报错不装成功，`Report` 加 `pushed`、命令输出打印推送条数；`ureq` 开 `json` feature；
  测试 +3（假 provider：只推带主键、报错不装成功、无目标不算错）
- **破坏性更新：禁止存任何 lark-cli 原始格式数据**——`Backend::call` 不再写 `raw/` 原样页，
  解信封、按主键实体化、补 `_sync` 后才落盘：消息进 `messages/<message_id>.json` + `index.json`
  （与 provider 同构）、草稿进 `drafts/<draft_id>.json`、附件进 `attachments/`；
  没有本地消费者的动作只进内存与操作日志；`store.rs` 的 `save_response` / `raw_dir` / `next_seq` 删除
- `Kind` 加 `Messages` 与 `Record{collection, key}` 两种产出形状：`im_chat_messages` /
  `im_messages_search` 落消息缓存，`mail_draft_create` 落草稿缓存（Studio 改读 `drafts/`）
- 新增 `tests/import.rs`：信封/数组/单条三种入参、目录跳过 `index.json` 并去重、
  加工落缓存计数、子命令文件与标准输入两条端到端；其余 raw 落盘断言改为「不留盘」断言

- 新增 `docs/consumption.md`：通用的增量消费模型（Source → Observation → Subscription → Consumer → Checkpoint），
  回答 qtcloud-feishu#1。含五个概念的边界、Position 与读位和 State 的分工、一次摄取多次分发的日志布局、
  至少一次语义下的提交协议与幂等策略、与 `engine.rs` 增量声明及 `store.rs` 落盘契约的接入方式、
  飞书群消息的第一阶段映射（顺序键用 `updated_at`、窗口扫描加重叠），以及七步落地顺序与各步判据

- 新增 `docs/gaps.md`：与真 `lark-cli` 的差距，分五组（真 CLI 跑通四步管道 / 状态可重建 / 批量 / 命令面 / 测试与待裁定），判断依据指向适配仓的案例集与手册。原 `TODO.md` 内容并入此文档后删除
  （实验室已收为骨架，对照项不列）

- 基础单元第 14 个动作 `im_chat_link`（`im chats link`，取群分享链接）：`validity_period` 走
  `--data '{"validity_period": "…"}'`（`week` / `year` / `permanently`）。边界（实测）：
  调用者得是群成员；**外部群机器人身份取不到**（API 232033），要么用用户身份。
  判据加两条：按登记拼出命令行、要永久有效时假 lark-cli 跟着回永久那份。
- 端到端加一条：两步定义「先取群链接（`as: 链接`）→ 发信（正文里填 `{{链接.share_link}}`）」，
  用假 lark-cli 记下的 argv 证明链接真的填进了正文。

- `src/paths.rs`：本机落盘位置按 XDG 基目录规范取——镜像（`raw/` 与 `cursor/`）落
  `<XDG_DATA_HOME>/qtcloud-feishu/`、流程状态落 `<XDG_STATE_HOME>/qtcloud-feishu/<名字>.json`、
  定义与流程落 `<XDG_CONFIG_HOME>/qtcloud-feishu/<名字>.yaml`、可重建产物落 `<XDG_CACHE_HOME>/qtcloud-feishu/`。
  变量没设或为空用缺省、给了相对路径当没设、`HOME` 也缺就报错（不猜）。判据 `tests/paths.rs` 七项；
  后端加 `Backend::with_mirror()`（不给 `store_root` 仍是不落盘的纯读）。

- **基础单元**（`src/resources/`）：六资源十三个动作按飞书资源分文件（`mail.rs` / `im.rs` /
  `vc.rs` / `task.rs` / `doc.rs` / `base.rs`），动作登记就是契约——命令、参数、必填、落盘名各写一处，
  后端按名字一次派发，不逐一写方法
- **串联器**（`src/engine.rs`）：读定义（YAML），把定义展开成一串基础单元的活动——参数模板
  （含「上一步的输出喂给下一步」）、按「出」表把产出起成我们的话、增量游标
- **执行器**（`src/flow.rs`）：读流程与定义，按状态机推格——检查成立才推、动作先做失败不挪格、
  人 / 半自动只记待办、状态可从飞书侧重建
- **落盘契约**（`src/store.rs`）：`raw/<资源>/<动作>/<页序>.json` 原样响应、附件原件、游标
- **命令行三个子命令**：`units` / `unit`（含 `--page-all` 与 `--cursor` 的受控拉取）、
  `definitions` / `define`、`flow status` / `flow run`
- 测试：15 项单元测试（登记拼命令行、模板选择器、增量、状态机三条规矩）+ 9 项端到端测试
  （真二进制 + 测试自己生成的假 lark-cli 与夹具）

### Changed

- 迁入指南（`docs/dev-guide/`）：顺序拆出 `im_chat_search` 先行——班级群取数链第一步（群名 → chat_id）
  与聊天搜索、群通知的共同前置，动作断言先十六后十七；补 `+chat-search` 真 CLI 冒烟事实
  （2026-12-04：参数在表、返回 `data.chats`、`data.total` 有命中也可能报 0）与同一份群消息
  过两遍 `import` 的去重判据；修正三处过时表述（动作数量十六、命令面已有 `import`、邮件发送已迁入）

- 文档去掉对实验室的同步拷贝依赖：实验室 `examples/quanttide-feishu-lab` 已收为骨架，流程 YAML、
  夹具与测试设施的正本在本仓库——`CONTRIBUTING.md` 方法改为两步（样例先写 → 共用代码才提炼），
  删「同步拷贝」一节；`README.md`、`docs/index.md` 的实验室引用同步改写

- 样例 `examples/qtrecurit.rs`：入口由群二维码改为群邀请链接——流程
  `pipelines/send-invite-email.yaml` 第一条迁移去附件、`subject`/`body` 改用业务手册「邀请进群」话术；
  `Mail` 加 `subject`，`Entry` 加 `name`（从投递主题「岗位-姓名-学校-时长」解析），
  `perform` 把 `{{候选人.姓名}}` 与 `{{邀请链接}}` 一并填进正文。

- 样例 `examples/qtrecurit.rs`：流程 YAML 提出独立文件 `examples/pipelines/send-invite-email.yaml`，源码改用
  `include_str!` 嵌入（编译期常量，行为不变）；YAML 现可直接编辑、高亮、diff，仍与实验室
  `tests/fixtures/flows/recruitment.yaml` 同步拷贝。

- `README.md` / `docs/index.md` 退回你自己的原文——此前我改写过一版，描述的是已被撤下的命令面；
  README 另补一节「落盘位置（XDG）」。

- 样例 `examples/qtrecurit.rs`：动作可以先「先取」一样东西再执行——发群二维码之前先取群邀请链接，
  按 `{{邀请链接}}` 填进邮件正文模板（模板仍在样例的流程里）。契约加第四种能力 `chat_link`
  （mock 给确定性链接），新增一条测试钉住"正文里带上了链接"。
  两条已知边界：真取链接要**用户身份**（本机 user token 缺失，需 `lark-cli auth login`）；
  且**外部群机器人身份取不到**（API 232033）——实训基地群是外部群。

- **测试全部搬出 `src/`**：`src/` 只放实现，六份测试与假 lark-cli、夹具都在 `tests/`
  （`tests/support/mod.rs` 是共用的假 CLI 与夹具，测试自己写到临时目录；argv 由假 CLI 记日志，
  不为实现开测试口子）。为此加了库目标 `src/lib.rs`——集成测试只能通过库调实现；
  `src/main.rs` 仍是骨架（命令面未定，命令行入口暂不接库）。

- **命令面撤下**：`main.rs` 回到骨架（子命令未定义），不暴露 `unit` / `define` / `flow` 之类子命令——
  命令面等形状定了再接。基础单元、串联器、执行器、落盘、后端都留在 `src/`，端到端测试收进
  `src/e2e.rs`（真进程 + 假 lark-cli），不经过命令行。
- 退役 `examples/qtrecurit.rs`：流程调度逻辑从样例提炼进 `src/`，样例不再自带一份内嵌流程 YAML
  与能力层；跨语言对照改为「同一份配置，实验室（Python）与本 CLI（Rust）跑同一批夹具」
- `chrono` / `serde` / `serde_json` / `serde_yaml` 由开发依赖转为运行依赖（CLI 现在自己读配置）；
  新增 `ureq`（按 lark-cli 给的 download_url 取附件字节）

### Fixed

- 消息索引写读不对称（2026-12-04 真群拉取踩到）：真实 `chat-messages-list` 消息不带 `chat_name`，
  摘要写盘省略空值、读回却要求该字段——自己写的索引自己读不通；读侧补 `serde(default)` + 回归测试

## [0.0.1] - 2026-10-11

初始版本。
