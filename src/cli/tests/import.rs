//! 导入：lark-cli 的原始结构 → 加工 → 本地 `messages/` 缓存。
//!
//! 不调 lark-cli（入参是已有的原始输出），不连 provider（连接后置，本地先存云端同构结构）。

mod fake_lark_cli;

use qtcloud_feishu_cli::import;
use qtcloud_feishu_cli::store::RawStore;
use serde_json::{Value, json};

fn message(id: &str) -> Value {
    json!({
        "message_id": id,
        "chat_id": "oc_group",
        "chat_name": "量潮科技",
        "content": "正文",
        "create_time": "2026-11-02 20:27",
        "msg_type": "text",
        "sender": { "id": "ou_x", "name": "张果" },
        "deleted": false
    })
}

fn envelope(messages: &[Value]) -> Value {
    json!({
        "ok": true,
        "identity": "user",
        "data": { "has_more": false, "messages": messages, "page_token": "", "total": messages.len() }
    })
}

#[test]
fn 信封消息数组与带主键的单条都认() {
    assert_eq!(
        import::messages_of(&envelope(&[message("om_1"), message("om_2")])).len(),
        2,
        "信封取 data.messages"
    );
    assert_eq!(
        import::messages_of(&json!([message("om_1")])).len(),
        1,
        "数组整段取"
    );
    assert_eq!(
        import::messages_of(&message("om_1")).len(),
        1,
        "带 message_id 的单条自己就是一条"
    );
    assert!(
        import::messages_of(&json!({"ok": true, "data": {"share_link": "https://x"}})).is_empty(),
        "非消息的信封不取"
    );
}

#[test]
fn 目录读全部_跳过索引并去重() {
    let dir = fake_lark_cli::tmp_dir("import_dir");
    std::fs::write(
        dir.join("a.json"),
        envelope(&[message("om_1"), message("om_2")]).to_string(),
    )
    .unwrap();
    std::fs::write(
        dir.join("b.json"),
        json!([message("om_1"), message("om_3")]).to_string(),
    )
    .unwrap();
    // 缓存自己的索引混在目录里也不能当成数据
    std::fs::write(
        dir.join("index.json"),
        json!([{"message_id": "om_9", "create_time": "2026-11-02 20:27"}]).to_string(),
    )
    .unwrap();

    let messages = import::collect(dir.to_str().unwrap()).unwrap();
    let ids: Vec<&str> = messages
        .iter()
        .map(|item| item["message_id"].as_str().unwrap())
        .collect();
    assert_eq!(ids, vec!["om_1", "om_2", "om_3"], "同 id 去重，索引跳过");
}

#[test]
fn 读不到的来源报错() {
    let err = import::collect("/definitely/not/here.json").unwrap_err();
    assert!(err.contains("读不到"), "{err}");
}

#[test]
fn 加工后写进本地缓存() {
    let store = RawStore::new(fake_lark_cli::tmp_dir("import_store"));
    let source = fake_lark_cli::tmp_dir("import_source").join("lark.json");
    std::fs::write(
        &source,
        envelope(&[message("om_1"), json!({"content": "没有主键"})]).to_string(),
    )
    .unwrap();

    let report = import::run(source.to_str().unwrap(), &store).unwrap();
    assert_eq!(report.received, 2);
    assert_eq!(report.written, 1, "没有主键的存不下");
    assert_eq!(report.skipped, 1);

    let stored: Value =
        serde_json::from_str(&std::fs::read_to_string(store.message_path("om_1")).unwrap())
            .unwrap();
    assert_eq!(stored["content"], "正文", "字段原样");
    assert_eq!(stored["_sync"]["from"], "import", "记来路");
    let index: Vec<Value> = serde_json::from_str(
        &std::fs::read_to_string(store.messages_dir().join("index.json")).unwrap(),
    )
    .unwrap();
    assert_eq!(index.len(), 1);
}

#[test]
fn 子命令从文件把原始输出加工进缓存() {
    let dir = fake_lark_cli::tmp_dir("import_bin");
    let xdg = dir.join("xdg");
    let source = dir.join("lark-output.json");
    std::fs::write(&source, envelope(&[message("om_bin_1")]).to_string()).unwrap();

    let out = std::process::Command::new(env!("CARGO_BIN_EXE_qtcloud-feishu"))
        .args(["import", "--from"])
        .arg(&source)
        .env("XDG_DATA_HOME", &xdg)
        .output()
        .unwrap();
    assert!(
        out.status.success(),
        "{}",
        String::from_utf8_lossy(&out.stderr)
    );
    let stdout = String::from_utf8_lossy(&out.stdout);
    assert!(stdout.contains("写入 messages/ 1 条"), "{stdout}");
    assert!(
        xdg.join("qtcloud-feishu/messages/om_bin_1.json").exists(),
        "落进 XDG 数据目录"
    );
}

#[test]
fn 子命令从标准输入导入且空输入不算错() {
    let dir = fake_lark_cli::tmp_dir("import_stdin");

    // 空输入：没有消息，成功退出
    let empty = std::process::Command::new(env!("CARGO_BIN_EXE_qtcloud-feishu"))
        .args(["import"])
        .env("XDG_DATA_HOME", dir.join("xdg-empty"))
        .stdin(std::process::Stdio::null())
        .output()
        .unwrap();
    assert!(
        empty.status.success(),
        "{}",
        String::from_utf8_lossy(&empty.stderr)
    );
    assert!(
        String::from_utf8_lossy(&empty.stdout).contains("来源里没有消息"),
        "{}",
        String::from_utf8_lossy(&empty.stdout)
    );

    // 有输入：加工进缓存
    let mut child = std::process::Command::new(env!("CARGO_BIN_EXE_qtcloud-feishu"))
        .args(["import"])
        .env("XDG_DATA_HOME", dir.join("xdg"))
        .stdin(std::process::Stdio::piped())
        .stdout(std::process::Stdio::piped())
        .stderr(std::process::Stdio::piped())
        .spawn()
        .unwrap();
    {
        use std::io::Write;
        child
            .stdin
            .take()
            .unwrap()
            .write_all(envelope(&[message("om_stdin_1")]).to_string().as_bytes())
            .unwrap();
    }
    let out = child.wait_with_output().unwrap();
    assert!(
        out.status.success(),
        "{}",
        String::from_utf8_lossy(&out.stderr)
    );
    assert!(
        dir.join("xdg/qtcloud-feishu/messages/om_stdin_1.json")
            .exists(),
        "标准输入的数据也落缓存"
    );
}

/// 起一个一次性假 provider：收一个 POST，回固定状态与响应体，把请求体交回断言。
fn fake_provider(status: &str, body: &str) -> (String, std::sync::mpsc::Receiver<String>) {
    use std::io::{Read, Write};
    let listener = std::net::TcpListener::bind("127.0.0.1:0").unwrap();
    let addr = listener.local_addr().unwrap();
    let (tx, rx) = std::sync::mpsc::channel();
    let status = status.to_string();
    let body = body.to_string();
    std::thread::spawn(move || {
        let Ok((mut stream, _)) = listener.accept() else {
            return;
        };
        let mut buf = Vec::new();
        let mut chunk = [0u8; 8192];
        // 读到「头结束 + Content-Length 字节的体」为止
        let (body_start, content_len) = loop {
            match stream.read(&mut chunk) {
                Ok(0) => return,
                Ok(n) => buf.extend_from_slice(&chunk[..n]),
                Err(_) => return,
            }
            let Some(header_end) = buf.windows(4).position(|w| w == b"\r\n\r\n") else {
                continue;
            };
            let headers = String::from_utf8_lossy(&buf[..header_end]).to_ascii_lowercase();
            let len = headers
                .lines()
                .find_map(|line| line.strip_prefix("content-length:"))
                .and_then(|value| value.trim().parse::<usize>().ok())
                .unwrap_or(0);
            if buf.len() >= header_end + 4 + len {
                break (header_end + 4, len);
            }
        };
        tx.send(String::from_utf8_lossy(&buf[body_start..body_start + content_len]).to_string())
            .ok();
        let response = format!(
            "HTTP/1.1 {status}\r\nContent-Type: application/json\r\nContent-Length: {}\r\nConnection: close\r\n\r\n{body}",
            body.len()
        );
        let _ = stream.write_all(response.as_bytes());
    });
    (format!("http://{addr}"), rx)
}

#[test]
fn 推送provider只推带主键的() {
    let (url, rx) = fake_provider("200 OK", r#"{"written":2,"skipped":0,"errors":[]}"#);
    let pushed = import::push_to_provider(
        &url,
        &[
            message("om_p1"),
            message("om_p2"),
            json!({"content": "没有 id"}),
        ],
    )
    .unwrap();
    assert_eq!(pushed, 2, "回执几条就是推了几条");
    let body = rx.recv().unwrap();
    assert!(body.contains("om_p1") && body.contains("om_p2"), "{body}");
    assert!(!body.contains("没有 id"), "无主键的不推：{body}");
}

#[test]
fn provider报错时不装成功() {
    let (url, _rx) = fake_provider("500 Internal Server Error", r#"{"error":"落盘失败"}"#);
    let err = import::push_to_provider(&url, &[message("om_x")]).unwrap_err();
    assert!(err.contains("500"), "{err}");
}

#[test]
fn 没有可推的不算错() {
    // 空目标在发请求前就返回，打不通的地址也无所谓
    let pushed =
        import::push_to_provider("http://127.0.0.1:1", &[json!({"content": "无 id"})]).unwrap();
    assert_eq!(pushed, 0);
}
