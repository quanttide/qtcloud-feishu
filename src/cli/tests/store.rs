//! 落盘契约：只存加工后的数据——消息与草稿的实体缓存、附件原件、游标。

mod fake_lark_cli;

use qtcloud_feishu_cli::store::RawStore;
use serde_json::{Value, json};

/// 一条加工好的消息（形状同 lark-cli 输出 + 缓存字段）。
fn message(id: &str, time: &str, sender: &str) -> Value {
    json!({
        "message_id": id,
        "chat_id": "oc_group",
        "chat_name": "量潮科技",
        "content": "正文",
        "create_time": time,
        "msg_type": "text",
        "sender": { "id": "ou_x", "name": sender, "sender_type": "user" },
        "deleted": false
    })
}

#[test]
fn 消息按云端结构落缓存() {
    let store = RawStore::new(fake_lark_cli::tmp_dir("store_messages"));
    let written = store
        .save_messages(
            &[
                message("om_2", "2026-11-02 20:31", "李四"),
                message("om_1", "2026-11-02 20:27", "张果"),
            ],
            "im_messages_search",
        )
        .unwrap();
    assert_eq!(written, 2);

    let path = store.message_path("om_1");
    assert!(
        path.ends_with("messages/om_1.json"),
        "一实体一文件，文件名是 message_id：{}",
        path.display()
    );
    let stored: Value = serde_json::from_str(&std::fs::read_to_string(&path).unwrap()).unwrap();
    assert_eq!(stored["content"], "正文", "字段原样保留");
    assert_eq!(stored["_sync"]["from"], "im_messages_search", "记来路");
    assert!(stored["_sync"]["at"].is_string());

    let index: Vec<Value> = serde_json::from_str(
        &std::fs::read_to_string(store.messages_dir().join("index.json")).unwrap(),
    )
    .unwrap();
    assert_eq!(index.len(), 2);
    assert_eq!(index[0]["message_id"], "om_1", "按 create_time 升序");
    assert_eq!(index[0]["sender"], "张果", "sender 取名字");
    assert_eq!(index[0]["chat_name"], "量潮科技");
    assert_eq!(index[1]["create_time"], "2026-11-02 20:31");
    assert_eq!(index[0]["deleted"], false);
}

#[test]
fn 同一条消息重复存只留一条且内容覆盖() {
    let store = RawStore::new(fake_lark_cli::tmp_dir("store_upsert"));
    store
        .save_messages(&[message("om_1", "2026-11-02 20:27", "张果")], "import")
        .unwrap();
    let mut updated = message("om_1", "2026-11-02 20:27", "张果");
    updated["content"] = json!("改过了");
    store.save_messages(&[updated], "import").unwrap();

    let stored: Value =
        serde_json::from_str(&std::fs::read_to_string(store.message_path("om_1")).unwrap())
            .unwrap();
    assert_eq!(stored["content"], "改过了", "同 id 覆盖");
    let index: Vec<Value> = serde_json::from_str(
        &std::fs::read_to_string(store.messages_dir().join("index.json")).unwrap(),
    )
    .unwrap();
    assert_eq!(index.len(), 1, "索引同 id 去重，不堆行");
}

#[test]
fn 没有主键的消息存不下() {
    let store = RawStore::new(fake_lark_cli::tmp_dir("store_noid"));
    let no_id = json!({"content": "没有 id"});
    let bad_id = json!({"message_id": "../escape", "content": "想逃"});
    let written = store.save_messages(&[no_id, bad_id], "import").unwrap();
    assert_eq!(written, 0, "缺主键与带路径分隔符的都存不下");
    let files: Vec<_> = std::fs::read_dir(store.messages_dir())
        .unwrap()
        .flatten()
        .collect();
    assert!(files.is_empty(), "存不下的不该留下半截文件");
}

#[test]
fn 草稿记录按主键落缓存() {
    let store = RawStore::new(fake_lark_cli::tmp_dir("store_draft"));
    let path = store
        .save_record(
            "drafts",
            "mock-draft-001",
            &json!({"draft_id": "mock-draft-001"}),
            "mail_draft_create",
        )
        .unwrap();
    assert!(path.ends_with("drafts/mock-draft-001.json"));
    let stored: Value = serde_json::from_str(&std::fs::read_to_string(&path).unwrap()).unwrap();
    assert_eq!(stored["draft_id"], "mock-draft-001", "解开信封后的记录");
    assert_eq!(stored["_sync"]["from"], "mail_draft_create");
}

#[test]
fn 集合名与主键不带路径分隔符() {
    let store = RawStore::new(fake_lark_cli::tmp_dir("store_safe"));
    let record = json!({"x": 1});
    assert!(
        store.save_record("a/b", "id", &record, "t").is_err(),
        "集合名不许带分隔符"
    );
    assert!(
        store.save_record("drafts", "../x", &record, "t").is_err(),
        "主键不许带分隔符"
    );
}

#[test]
fn 附件各自成目录并保持原名() {
    let store = RawStore::new(fake_lark_cli::tmp_dir("store_att"));
    let path = store
        .save_attachment("m-1-att-0", "简历.txt", b"hi")
        .unwrap();
    assert!(path.ends_with("attachments/m-1-att-0/简历.txt"));
    assert_eq!(path.parent().unwrap().file_name().unwrap(), "m-1-att-0");
    assert_eq!(path.file_name().unwrap(), "简历.txt");
    assert_eq!(std::fs::read(&path).unwrap(), b"hi");
}

#[test]
fn 游标另存并带时间戳() {
    let store = RawStore::new(fake_lark_cli::tmp_dir("store_cursor"));
    store.set_cursor("mail", "2026-10-02").unwrap();
    let text = std::fs::read_to_string(store.cursor_path("mail")).unwrap();
    assert!(text.contains("2026-10-02"), "{text}");
    assert!(text.contains("updated_at"), "{text}");
}

#[test]
fn 不带chat_name的索引写后能读回() {
    // 真实 chat-messages-list 的消息没有 chat_name 字段：写入时空值被省略，
    // 第二次保存要读回第一的索引——读侧必须有默认值，否则自己写的索引自己读不通。
    let store = RawStore::new(fake_lark_cli::tmp_dir("store_no_chat_name"));
    let bare = json!({
        "message_id": "om_bare",
        "chat_id": "oc_group",
        "content": "没有 chat_name 的真实形状",
        "create_time": "2026-12-04 14:28",
        "msg_type": "text",
        "sender": { "id": "ou_x", "name": "张果" }
    });
    assert_eq!(store.save_messages(&[bare], "import").unwrap(), 1);
    // 第二次保存会先读回上次的索引
    let next = json!({
        "message_id": "om_bare_2",
        "chat_id": "oc_group",
        "create_time": "2026-12-04 14:29",
        "msg_type": "text",
        "sender": { "id": "ou_x", "name": "张果" }
    });
    assert_eq!(store.save_messages(&[next], "import").unwrap(), 1);
}
