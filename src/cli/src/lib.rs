//! qtcloud-feishu：基础单元 + 串联器 + 执行器。
//!
//! ```text
//! resources/  基础单元：六资源十六个动作（登记就是契约，按飞书资源分文件）
//! engine.rs   串联器：读定义，把定义展开成一串基础单元的活动
//! flow.rs     执行器：读流程与定义推格（检查成立才推、动作先做失败不挪格）
//! store.rs    落盘契约：messages/ + drafts/ + attachments/ + cursor/（只存加工后的数据）
//! paths.rs   本机放哪：按 XDG 基目录规范取 data / state / config / cache
//! backend.rs  后端：拼 argv、跑 lark-cli、解信封、加工后落缓存
//! import.rs   导入：把 lark-cli 的原始结构加工进本地 messages/ 缓存
//! ```
//!
//! 命令面刚起步（`main.rs` 只有 `import` 一个子命令：入参可以是 lark-cli 原始输出，
//! 加工后落本地缓存，不调 lark-cli、不连 provider）；其余子命令等形状定形再接。
//! 测试全在 `tests/`（含假 lark-cli 与夹具，测试自己写到临时目录），`src/` 只放实现。

pub mod backend;
pub mod engine;
pub mod flow;
pub mod import;
pub mod paths;
pub mod resources;
pub mod store;
