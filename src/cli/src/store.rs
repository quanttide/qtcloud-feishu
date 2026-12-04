//! 落盘契约：只存加工后的数据——消息与草稿按实体落缓存，附件落原件，游标记读位。
//!
//! ```text
//! <root>/
//!   messages/<message_id>.json                消息缓存：与 provider 同构，一实体一文件
//!   messages/index.json                       消息摘要表，create_time 升序
//!   drafts/<draft_id>.json                    草稿缓存：解开信封后的草稿记录
//!   attachments/<附件id>/<原文件名>            附件原件（文件内容，不是接口响应）
//!   cursor/<资源>.json                        {"cursor": …, "updated_at": …}
//! ```
//!
//! 四条规矩（这一层存在的全部理由）：
//!
//! 1. **禁止原始数据**：lark-cli 的原始结构（含 `ok`/`data` 信封的响应）只在内存里过一遍——
//!    解开信封、按主键实体化、补 `_sync` 来路之后才落盘；盘上没有一份是接口原样响应。
//! 2. **无业务名**：路径里只有集合名与飞书 id。不出现邮箱、人名、来源。
//! 3. **游标只在整段拉完后前进**：`set_cursor` 由调用方在拉完时调，中途失败不推游标。
//! 4. **消息的事实源在云端，本地是缓存**：缓存可覆盖、可重建、可整体删掉重来，
//!    `messages/` 的结构与 provider 一字不差（见 `docs/api-references/provider.md`）。
//!
//! 名字先不动：`RawStore` 这个名字是历史（以前存原样响应），改名归用户定。

use std::fs;
use std::path::PathBuf;

use serde::{Deserialize, Serialize};
use serde_json::Value;

pub struct RawStore {
    root: PathBuf,
}

impl RawStore {
    pub fn new(root: impl Into<PathBuf>) -> Self {
        RawStore { root: root.into() }
    }

    // ── 消息缓存：与 provider 同构的 messages/ ─────────────

    /// 消息缓存根：`<root>/messages/`。
    pub fn messages_dir(&self) -> PathBuf {
        self.root.join("messages")
    }

    /// 单条消息：`<root>/messages/<message_id>.json`。
    pub fn message_path(&self, message_id: &str) -> PathBuf {
        self.messages_dir().join(format!("{message_id}.json"))
    }

    /// 摘要表：`<root>/messages/index.json`。
    fn index_path(&self) -> PathBuf {
        self.messages_dir().join("index.json")
    }

    /// 存一批消息：按 `message_id` 覆盖写单条文件，摘要进索引（同 id 去重、按时间升序）。
    /// 没有 `message_id` 或带路径分隔符的消息存不下，跳过；返回写入条数。
    pub fn save_messages(&self, messages: &[Value], source: &str) -> std::io::Result<usize> {
        fs::create_dir_all(self.messages_dir())?;
        let mut index = self.load_index()?;
        let now = now();
        let mut written = 0;
        for message in messages {
            let Some(id) = message.get("message_id").and_then(Value::as_str) else {
                continue;
            };
            if !valid_id(id) {
                continue;
            }
            let stored = stamped(message, source, &now);
            write_json(&self.message_path(id), &stored)?;
            upsert_message(&mut index, summarize(&stored));
            written += 1;
        }
        if written > 0 {
            self.save_index(&index)?;
        }
        Ok(written)
    }

    /// 读摘要表；还没建过返回空表。
    fn load_index(&self) -> std::io::Result<Vec<MessageSummary>> {
        let text = match fs::read_to_string(self.index_path()) {
            Ok(text) => text,
            Err(err) if err.kind() == std::io::ErrorKind::NotFound => return Ok(Vec::new()),
            Err(err) => return Err(err),
        };
        let mut list: Vec<MessageSummary> = serde_json::from_str(&text).map_err(|err| {
            std::io::Error::new(
                std::io::ErrorKind::InvalidData,
                format!("index.json 读不通：{err}"),
            )
        })?;
        sort_messages(&mut list);
        Ok(list)
    }

    /// 排序后写回索引。
    fn save_index(&self, list: &[MessageSummary]) -> std::io::Result<()> {
        let mut sorted = list.to_vec();
        sort_messages(&mut sorted);
        let value = serde_json::to_value(&sorted)
            .map_err(|err| std::io::Error::new(std::io::ErrorKind::InvalidData, err.to_string()))?;
        write_json(&self.index_path(), &value)
    }

    // ── 实体缓存：草稿这类按主键落一条的记录 ───────────────

    /// 存一条加工后的记录：`<root>/<collection>/<id>.json`，补 `_sync` 来路。
    pub fn save_record(
        &self,
        collection: &str,
        id: &str,
        record: &Value,
        source: &str,
    ) -> std::io::Result<PathBuf> {
        if collection.is_empty() || collection.contains('/') || collection.contains('\\') {
            return Err(std::io::Error::new(
                std::io::ErrorKind::InvalidInput,
                format!("集合名不合法：{collection}"),
            ));
        }
        if !valid_id(id) {
            return Err(std::io::Error::new(
                std::io::ErrorKind::InvalidInput,
                format!("主键不合法：{id}"),
            ));
        }
        let path = self.root.join(collection).join(format!("{id}.json"));
        write_json(&path, &stamped(record, source, &now()))?;
        Ok(path)
    }

    // ── 附件原件与游标 ─────────────────────────────────

    /// 附件原件：`<root>/attachments/<附件id>/<原文件名>`（文件内容，不是接口响应）。
    pub fn attachment_path(&self, attachment_id: &str, filename: &str) -> PathBuf {
        self.root
            .join("attachments")
            .join(attachment_id)
            .join(filename)
    }

    pub fn save_attachment(
        &self,
        attachment_id: &str,
        filename: &str,
        data: &[u8],
    ) -> std::io::Result<PathBuf> {
        let path = self.attachment_path(attachment_id, filename);
        if let Some(dir) = path.parent() {
            fs::create_dir_all(dir)?;
        }
        fs::write(&path, data)?;
        Ok(path)
    }

    pub fn cursor_path(&self, resource: &str) -> PathBuf {
        self.root.join("cursor").join(format!("{resource}.json"))
    }

    pub fn set_cursor(&self, resource: &str, cursor: &str) -> std::io::Result<PathBuf> {
        let path = self.cursor_path(resource);
        if let Some(dir) = path.parent() {
            fs::create_dir_all(dir)?;
        }
        let payload = serde_json::json!({
            "cursor": cursor,
            "updated_at": now(),
        });
        write_json(&path, &payload)?;
        Ok(path)
    }
}

/// 消息索引的一行：字段与 provider 的摘要一致（见 `docs/api-references/provider.md`）。
/// `create_time` 是飞书原格式 `YYYY-MM-DD HH:MM`，字典序即时间序。
#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct MessageSummary {
    pub message_id: String,
    pub chat_id: String,
    // 真实的 `chat-messages-list` 消息不带 chat_name：写时空值被省略，读回必须有默认值
    //（否则自己写的索引自己读不通——2026-12-04 真群拉取踩过）
    #[serde(skip_serializing_if = "String::is_empty", default)]
    pub chat_name: String,
    pub sender: String,
    pub create_time: String,
    pub msg_type: String,
    pub deleted: bool,
}

/// 按 `create_time` 升序（同分按 `message_id`），与 provider 的排序一致。
fn sort_messages(list: &mut [MessageSummary]) {
    list.sort_by(|a, b| {
        a.create_time
            .cmp(&b.create_time)
            .then_with(|| a.message_id.cmp(&b.message_id))
    });
}

/// 同 id 先删后加，索引不堆重复行。
fn upsert_message(list: &mut Vec<MessageSummary>, summary: MessageSummary) {
    list.retain(|item| item.message_id != summary.message_id);
    list.push(summary);
}

/// 从消息对象取索引字段；`sender` 取名字（对象取 name，字符串原样）。
fn summarize(message: &Value) -> MessageSummary {
    let text = |value: Option<&Value>| {
        value
            .and_then(Value::as_str)
            .unwrap_or_default()
            .to_string()
    };
    MessageSummary {
        message_id: text(message.get("message_id")),
        chat_id: text(message.get("chat_id")),
        chat_name: text(message.get("chat_name")),
        sender: match message.get("sender") {
            Some(Value::String(name)) => name.clone(),
            Some(other) => text(other.get("name")),
            None => String::new(),
        },
        create_time: text(message.get("create_time")),
        msg_type: text(message.get("msg_type")),
        deleted: message
            .get("deleted")
            .and_then(Value::as_bool)
            .unwrap_or(false),
    }
}

/// 补 `_sync` 来路：这批数据是谁写进来的。
fn stamped(record: &Value, source: &str, at: &str) -> Value {
    let mut stored = record.clone();
    if let Value::Object(fields) = &mut stored {
        fields.insert(
            "_sync".to_string(),
            serde_json::json!({ "at": at, "from": source }),
        );
    }
    stored
}

/// 主键安全：非空、不是目录名、不带路径分隔符。
fn valid_id(id: &str) -> bool {
    !id.is_empty() && id != "." && id != ".." && !id.contains('/') && !id.contains('\\')
}

/// 漂亮 JSON + 末尾换行。
fn write_json(path: &PathBuf, value: &Value) -> std::io::Result<()> {
    if let Some(dir) = path.parent() {
        fs::create_dir_all(dir)?;
    }
    fs::write(path, format!("{}\n", serde_json::to_string_pretty(value)?))
}

fn now() -> String {
    // 与 provider 的 `_sync.at` 契约一致：RFC3339 秒精度、本地时区
    chrono::Local::now().to_rfc3339_opts(chrono::SecondsFormat::Secs, false)
}
