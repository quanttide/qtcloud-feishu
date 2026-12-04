# qtcloud-feishu CLI 飞书功能迁入指南

本目录收 qtcloud-connect 飞书能力的迁入方案：每项功能一篇，先写现状与边界，再写落到 qtcloud-feishu 的实现方式与迁移步骤。本文只做总览与排序，细节在各篇里。

## 背景

qtcloud-connect 的 CLI 里有一批直接调用 lark-cli 的能力：邮件发送、群通知、聊天搜索、邮件投递统计、聊天知识提取。这些能力依赖飞书平台细节，与共识业务无关。qtcloud-feishu 的定位是飞书适配层，平台部分迁到这里，qtcloud-connect 只留共识、Provider 与 Studio。

迁移不是原样搬代码。qtcloud-connect 的 `main.rs` 目前只接共识、通知与邮件三个子命令，聊天搜索、邮件拉取、报告与知识提取只以库和示例存在。现状描述以 qtcloud-connect v0.1.0（`9795fad`）为准。qtcloud-feishu 已经有自己的骨架：基础单元按资源登记、串联器读定义、执行器读流程、落盘按加工后的缓存与游标。迁入的功能要长在这套骨架上，避免仓库里出现第二套命令行实现。

当前的高频用法是取班级群信息，加工进课程云、学习云等域：群名换成 chat_id、按群拉消息进 `messages/` 缓存，领域侧读同一份缓存自己加工。取数链缺的第一步就是群名 → chat_id，`im_chat_search` 因此先于其余迁入项落地。

## 迁移原则

- 适配层只做去平台化，不做领域化：飞书字段、动作、落盘与游标进本仓；岗位分类、报告排版、话术与提示词留在领域仓。依据见[平台意图](../../../../../../data/intention/index.md)。
- 登记即契约：新增动作只改它所属的资源文件；资源与动作的数量表述、测试断言跟着改。
- 流程是数据：步骤、话术、状态与执行者写进 YAML，代码只保留平台机制。
- 写回人工确认：发信默认草稿，人确认后才发送；写操作失败不假装成功。
- 命令面仍不定义：`main.rs` 除已有的 `import` 外保持骨架，迁入以库能力、定义与测试落地，其余子命令等形状定形后再接。

## 功能清单

各篇提到的 `chat.rs`、`mail.rs` 一类文件，未注明路径时指 qtcloud-connect 的 `src/cli/src/`；`resources/im.rs` 一类指本 CLI 的 `src/`。

- [聊天记录搜索](im-search.md)：关键词跨群搜索。扩展现有动作并补一条定义，是聊天知识提取的输入。
- [群通知](im-notice.md)：群名与成员名解析后发 @ 消息。拆成三个基础单元加两条短定义。
- [邮件投递统计](mail-report.md)：收件箱与 Spam 的拉取、日期过滤与岗位统计。拉取迁入，分类与报告留在领域层。
- [邮件发送通道](mail-send.md)：草稿、直发、附件、超时与发送日志。两个新动作加一条定义，确认制由执行器表达。（已迁入，2026-10-29，状态见该篇）
- [聊天知识提取](im-extract.md)：搜索结果交给模型提取结构化知识。只交付输入侧，模型与提示词不进入本仓。

## 顺序与依赖

先补平台动作，再迁功能：

1. 先单独登记 `im_chat_search`（群名 → chat_id）：班级群取数链的第一步，聊天搜索与群通知都要用它；动作数量断言先从十六改到十七。
2. 扩 `im_messages_search` 的 `query`，新增 `contact_search_user`、`im_messages_send`，动作数量到十九、资源到七个。
3. 聊天记录搜索：只依赖上一步的搜索参数。
4. 群通知：依赖群搜索、人员搜索与消息发送三个动作。
5. 邮件投递统计：拉取动作已在仓库里，补定义、多文件夹游标与领域接线。
6. 邮件发送通道：已迁入（2026-10-29），状态见 [mail-send.md](mail-send.md)。
7. 聊天知识提取：依赖搜索动作，交付物是字段契约与领域侧接线说明。

顺序按依赖排。`im_chat_search` 是聊天搜索与群通知的共同前置，又正对班级群取数的缺口，排最前；邮件发送不依赖这批平台动作，已先一步迁入（2026-10-29）。

## 共性改动

资源从六个变成七个，动作从十六个变成十九个（`im_chat_search` 先行落地时先到十七个）。本 CLI 的 `src/lib.rs`、`src/resources/mod.rs`、`src/resources/action.rs` 的文件头与 `tests/resources.rs` 的数量断言要一起改。

假 lark-cli 的分支顺序要留意：`+messages-search`、`+messages-send` 必须排在 `+messages` 之前，否则会被宽匹配吞掉；`+draft-send` 要单独一条分支，现有模式都不覆盖它。

引擎选择器要补下标：群通知需要 `群.chats[0].chat_id` 这种取第一条命中的写法，现在的 `pick` 只认 `a.b`、`a[].b` 与备用取值。

落盘规则：**原始响应一律不落盘**——加工后按需落缓存（消息进 `messages/`、草稿进 `drafts/`，与 provider 同构；附件进 `attachments/`），没有本地消费者的动作只进内存与操作日志；正文类参数不进日志。

## 验收

每篇文档末尾给本功能的判据，统一入口是本仓测试：

```bash
cd src/cli
cargo fmt --check
cargo test --locked
cargo clippy --all-targets -- -D warnings
```

端到端用例走假 lark-cli，断言拼出的命令行与落盘的缓存文件；真 CLI 只做一次冒烟，不写进自动化。真 CLI 冒烟再加一条判据：同一份群消息过两遍 `import`，`messages/` 按 `message_id` 去重、不产生重复文件。

## 收尾

五项功能都通过判据后，qtcloud-connect 侧删除对应实现：`chat.rs`、`email.rs`、`extract.rs`、`mail.rs`、`notice.rs`、`report.rs`、`config.rs`、`cli_config.rs`，以及调用这些模块的两个示例。README、CHANGELOG 与 `lib.rs` 的导出同步收敛，CLI 只留 `consensus`。

发布顺序：先合 qtcloud-feishu 并打版本，再合 qtcloud-connect 的删除提交，最后更新根仓子模块指针。

## 待定

- 命令面形状：`units`、`define`、`flow` 是否恢复，决定发送日志与 dry-run 的对外入口。
- 草稿确认的落点：由命令面交互承担，还是写进流程；后者需要执行器保存草稿 id。→ 收进 [ROADMAP.md](../../ROADMAP.md) 阶段二
- 身份：哪些动作固定 `--as user`，哪些允许 bot；群链接与消息发送已确认要用用户身份。
- 敏感数据：聊天原文进入镜像后的目录权限，以及外发模型时的脱敏责任。

实施顺序与阶段判据见 [ROADMAP.md](../../ROADMAP.md)。
