package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// item 造一条最小可上传的消息。
func item(id, chat, sender, create string) json.RawMessage {
	obj := map[string]any{
		"message_id":  id,
		"chat_id":     chat,
		"chat_name":   "量潮科技",
		"content":     "内容",
		"create_time": create,
		"msg_type":    "text",
		"sender":      map[string]any{"id": "ou_zh3", "name": sender},
		"deleted":     false,
	}
	data, err := json.Marshal(obj)
	if err != nil {
		panic(err)
	}
	return data
}

func put(t *testing.T, st *Store, items ...json.RawMessage) (int, int, []ItemError) {
	t.Helper()
	written, skipped, rejected, err := st.PutAll(items, "test")
	if err != nil {
		t.Fatalf("PutAll 失败：%v", err)
	}
	return written, skipped, rejected
}

func TestPutAllWritesFileAndIndex(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "messages")
	st := New(dir)
	written, skipped, rejected := put(t, st, item("om_1", "oc_a", "张果", "2026-11-02 20:27"))

	if written != 1 || skipped != 0 || len(rejected) != 0 {
		t.Fatalf("written=%d skipped=%d rejected=%v", written, skipped, rejected)
	}
	data, err := os.ReadFile(filepath.Join(dir, "om_1.json"))
	if err != nil {
		t.Fatalf("单条文件没写出来：%v", err)
	}
	var obj map[string]any
	if err := json.Unmarshal(data, &obj); err != nil {
		t.Fatalf("单条文件不是 JSON：%v", err)
	}
	if obj["content"] != "内容" || obj["chat_id"] != "oc_a" {
		t.Fatalf("字段没原样保留：%v", obj)
	}
	sync, ok := obj["_sync"].(map[string]any)
	if !ok || sync["from"] != "test" {
		t.Fatalf("_sync 没写上：%v", obj["_sync"])
	}

	list, err := st.loadIndex()
	if err != nil || len(list) != 1 {
		t.Fatalf("index 里应该有一行：len=%d err=%v", len(list), err)
	}
	if list[0].Sender != "张果" || list[0].CreateTime != "2026-11-02 20:27" {
		t.Fatalf("摘要字段不对：%+v", list[0])
	}
}

func TestPutAllUpsertIsIdempotent(t *testing.T) {
	dir := t.TempDir()
	st := New(dir)
	put(t, st, item("om_1", "oc_a", "张果", "2026-11-02 20:27"))
	put(t, st, item("om_1", "oc_a", "张果", "2026-11-02 20:27"))

	list, err := st.loadIndex()
	if err != nil || len(list) != 1 {
		t.Fatalf("同 id 重复上传后索引应只有一行：len=%d err=%v", len(list), err)
	}
	files, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	// om_1.json + index.json
	if len(files) != 2 {
		t.Fatalf("不该产生副本，目录里应是两个文件：%v", files)
	}
}

func TestPutAllRejectsBadItems(t *testing.T) {
	st := New(t.TempDir())
	noID := json.RawMessage(`{"content":"没有 id"}`)
	notObj := json.RawMessage(`["数组"]`)
	badID := json.RawMessage(`{"message_id":"../escape"}`)

	written, skipped, rejected := put(t, st, item("om_1", "oc_a", "张果", "2026-11-02 20:27"), noID, notObj, badID)

	if written != 1 || skipped != 3 || len(rejected) != 3 {
		t.Fatalf("written=%d skipped=%d rejected=%v", written, skipped, rejected)
	}
	if rejected[0].Error != "缺 message_id" {
		t.Fatalf("缺 id 的拒绝理由不对：%v", rejected[0])
	}
	if _, err := st.Get("../escape"); err != ErrInvalidID {
		t.Fatalf("路径穿越的 id 应被拒：%v", err)
	}
}

func TestListFiltersSortsAndLimits(t *testing.T) {
	st := New(t.TempDir())
	put(t, st,
		item("om_3", "oc_a", "张果", "2026-11-02 20:27"),
		item("om_1", "oc_b", "李四", "2026-11-01 09:00"),
		item("om_2", "oc_a", "张果", "2026-11-03 08:15"),
	)

	all, err := st.List(Filter{})
	if err != nil || len(all) != 3 {
		t.Fatalf("全量应是三条：len=%d err=%v", len(all), err)
	}
	if all[0].MessageID != "om_1" || all[2].MessageID != "om_2" {
		t.Fatalf("应按 create_time 升序：%+v", all)
	}

	chat, err := st.List(Filter{ChatID: "oc_a"})
	if err != nil || len(chat) != 2 {
		t.Fatalf("按群过滤应是两条：len=%d err=%v", len(chat), err)
	}

	after, err := st.List(Filter{After: "2026-11-02 20:27"})
	if err != nil || len(after) != 1 || after[0].MessageID != "om_2" {
		t.Fatalf("after 是开区间：len=%d %+v", len(after), after)
	}

	sender, err := st.List(Filter{Sender: "李四"})
	if err != nil || len(sender) != 1 {
		t.Fatalf("按发送人过滤应是一条：len=%d err=%v", len(sender), err)
	}

	limited, err := st.List(Filter{Limit: 2})
	if err != nil || len(limited) != 2 {
		t.Fatalf("limit 应截断到两条：len=%d err=%v", len(limited), err)
	}
}

func TestListOnEmptyDir(t *testing.T) {
	st := New(filepath.Join(t.TempDir(), "not-created"))
	list, err := st.List(Filter{})
	if err != nil {
		t.Fatalf("目录不存在应返回空表而不是错：%v", err)
	}
	if list == nil || len(list) != 0 {
		t.Fatalf("空表应是非 nil 的空数组：%v", list)
	}
}

func TestGetReturnsOriginalBytes(t *testing.T) {
	st := New(t.TempDir())
	put(t, st, item("om_1", "oc_a", "张果", "2026-11-02 20:27"))

	data, err := st.Get("om_1")
	if err != nil {
		t.Fatalf("读单条失败：%v", err)
	}
	var obj map[string]any
	if err := json.Unmarshal(data, &obj); err != nil {
		t.Fatalf("读出来不是 JSON：%v", err)
	}
	if obj["msg_type"] != "text" {
		t.Fatalf("字段应原样：%v", obj)
	}
	if _, err := st.Get("om_missing"); err != ErrNotFound {
		t.Fatalf("不存在应报 not found：%v", err)
	}
}
