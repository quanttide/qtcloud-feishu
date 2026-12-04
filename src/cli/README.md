# qtcloud-feishu CLI

量潮飞书云命令行工具（Rust），命令名 `qtcloud-feishu`。

## 构建

```bash
cd src/cli
cargo build --release
```

## 用法

```bash
qtcloud-feishu --help

qtcloud-feishu import --from lark-output.json   # lark-cli 原始输出 → 本地 messages/ 缓存
cat lark-output.json | qtcloud-feishu import    # 也认标准输入（缺省）
```

`import` 是现在唯一的子命令：入参可以是 lark-cli 的任何原始输出（信封页、消息数组、单条消息），
**加工后**才落本地 `messages/` 缓存——解信封、按 `message_id` 实体化、补 `_sync` 来路、进摘要表；
原始响应一律不落盘。它不调 `lark-cli`；设了 `QTCLOUD_PROVIDER_URL` 时同批推给 provider
（`POST /messages`，按 `message_id` 覆盖，推送失败报错不装成功）。

库目标（`src/lib.rs`）里三样已经跑通并有测试：
基础单元（`resources/`，六资源十六个动作）、串联器（`engine.rs`，读定义把定义展开成一串活动）、
执行器（`flow.rs`，读流程与定义推格）。其余子命令等形状定形后从这里接上去。

## 示例

```bash
cargo run --example qtrecurit            # 量潮招聘流程调度器：一轮推到底，打印每人位置
cargo run --example qtrecurit -- --step  # 只推一步
```

`qtrecurit` 是量潮招聘流程调度器：流程 YAML 与样例同目录
（`pipelines/send-invite-email.yaml`，`include_str!` 嵌入），检查成立才推、动作先做失败不挪格、
人 / 半自动只记待办。原为实验室 Python 版的 Rust 重写；实验室已收为骨架，此处即正本。

## 落盘位置（XDG）

四类东西各归各的目录，都按 [XDG 基目录规范](https://specifications.freedesktop.org/basedir-spec/latest/)
取，环境变量没设或为空用缺省，给了相对路径当没设：

| 存什么 | 目录 | 环境变量 | 缺省 |
| :-- | :-- | :-- | :-- |
| 飞书数据缓存（镜像）：`messages/`、`drafts/`、`attachments/`、`cursor/` | `<data>/qtcloud-feishu/` | `XDG_DATA_HOME` | `~/.local/share` |
| 流程状态（谁在哪一格） | `<state>/qtcloud-feishu/<名字>.json` | `XDG_STATE_HOME` | `~/.local/state` |
| 定义与流程（我们的话） | `<config>/qtcloud-feishu/<名字>.yaml` | `XDG_CONFIG_HOME` | `~/.config` |
| 纯可重建的中间产物 | `<cache>/qtcloud-feishu/` | `XDG_CACHE_HOME` | `~/.cache` |

镜像为什么不放 cache：`messages/` 与 `drafts/` 是**加工后的实体**，事实源在飞书与云端，本地是缓存——
可覆盖、可重建、可整体删掉重来，但要长期在，所以落 data；流程状态能从飞书侧重建，但重启后要还在，
所以落 state。规则与判据在 `src/paths.rs`（`cargo test --test paths`）。
凭证不在这里——那是 `lark-cli` 自己的 keychain（`lark-cli auth status` 能看）。

实施顺序与设计反思见 [ROADMAP.md](ROADMAP.md)。

## 许可

[Apache License 2.0](../../LICENSE)
