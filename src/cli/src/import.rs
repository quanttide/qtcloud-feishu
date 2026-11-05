//! 导入：把 lark-cli 的原始结构加工进本地 `messages/` 缓存。
//!
//! 入参可以是 lark-cli 的任何原始输出（信封页、消息数组、单条消息），盘上只留加工后的实体
//! （解信封、按 `message_id` 实体化、补 `_sync` 来路、进摘要表）。不调 lark-cli、不连 provider——
//! 与 provider 的连接后置，本地先存云端同构的结构。

use std::collections::BTreeSet;
use std::io::Read;
use std::path::{Path, PathBuf};

use serde_json::Value;

use crate::store::RawStore;

/// 一次导入的结果。
#[derive(Debug, Default, PartialEq, Eq)]
pub struct Report {
    /// 来源里取到多少条消息（按 `message_id` 去重后）。
    pub received: usize,
    /// 写进缓存的条数。
    pub written: usize,
    /// 存不下的条数（缺 `message_id` 或主键不合法）。
    pub skipped: usize,
}

/// 从一份原始结构里取消息：信封 `data.messages`、消息数组、带 `message_id` 的单条消息都认；
/// 其他（非消息的信封、纯标量）一概不取。
pub fn messages_of(doc: &Value) -> Vec<Value> {
    if let Some(messages) = doc.pointer("/data/messages").and_then(Value::as_array) {
        return messages.clone();
    }
    match doc {
        Value::Array(items) => items.clone(),
        Value::Object(_) if doc.get("message_id").and_then(Value::as_str).is_some() => {
            vec![doc.clone()]
        }
        _ => Vec::new(),
    }
}

/// 读来源并加工成消息列表：
///
/// - `-`：标准输入（缺省）；
/// - 目录：里面全部 `*.json`（跳过缓存自己的 `index.json`，那是索引不是数据）；
/// - 其余按文件读。
///
/// 跨文档按 `message_id` 去重，保留先出现的；没有 `message_id` 的照收，交给存盘跳过并计数。
pub fn collect(source: &str) -> Result<Vec<Value>, String> {
    let mut docs: Vec<(String, String)> = Vec::new();
    if source == "-" {
        let mut text = String::new();
        std::io::stdin()
            .read_to_string(&mut text)
            .map_err(|err| format!("读标准输入失败：{err}"))?;
        docs.push(("-".to_string(), text));
    } else {
        let path = Path::new(source);
        if path.is_dir() {
            for path in json_files(path)? {
                let text = std::fs::read_to_string(&path)
                    .map_err(|err| format!("读 {} 失败：{err}", path.display()))?;
                docs.push((path.display().to_string(), text));
            }
        } else if path.is_file() {
            let text =
                std::fs::read_to_string(path).map_err(|err| format!("读 {source} 失败：{err}"))?;
            docs.push((source.to_string(), text));
        } else {
            return Err(format!("读不到：{source}"));
        }
    }

    let mut seen: BTreeSet<String> = BTreeSet::new();
    let mut out = Vec::new();
    for (from, text) in docs {
        if text.trim().is_empty() {
            continue; // 空输入＝没有消息，不是错
        }
        let doc: Value =
            serde_json::from_str(&text).map_err(|err| format!("{from} 不是 JSON：{err}"))?;
        for message in messages_of(&doc) {
            match message.get("message_id").and_then(Value::as_str) {
                Some(id) => {
                    if seen.insert(id.to_string()) {
                        out.push(message);
                    }
                }
                None => out.push(message), // 没主键的存盘时跳过，计入 skipped
            }
        }
    }
    Ok(out)
}

/// 加工后写进本地 `messages/` 缓存。
pub fn run(source: &str, store: &RawStore) -> Result<Report, String> {
    let messages = collect(source)?;
    let received = messages.len();
    let written = store
        .save_messages(&messages, "import")
        .map_err(|err| format!("落盘失败：{err}"))?;
    Ok(Report {
        received,
        written,
        skipped: received - written,
    })
}

/// 目录里的 JSON 文件，按文件名排序；`index.json` 是缓存自己的索引，跳过。
fn json_files(dir: &Path) -> Result<Vec<PathBuf>, String> {
    let mut files: Vec<PathBuf> = std::fs::read_dir(dir)
        .map_err(|err| format!("读目录 {} 失败：{err}", dir.display()))?
        .flatten()
        .map(|entry| entry.path())
        .filter(|path| path.extension().is_some_and(|ext| ext == "json"))
        .filter(|path| path.file_name().is_some_and(|name| name != "index.json"))
        .collect();
    files.sort();
    Ok(files)
}
