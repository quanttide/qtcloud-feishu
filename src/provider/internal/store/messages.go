// Package store 消息镜像的落盘读写：`messages/<message_id>.json` 一个消息一个文件，
// `messages/index.json` 一张摘要表。
//
// 两条规矩：
//
//  1. 文件是事实源，索引是派生数据——索引坏了可以按文件重建，反过来不行；
//  2. 写入按 `message_id` 覆盖，重复上传不产生副本；字段原样保存，本层不改名不转格式。
package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// 列表的缺省条数与上限（超过上限按上限截断，不报错）。
const (
	DefaultLimit = 100
	MaxLimit     = 500
)

// ErrNotFound 单条文件不存在。
var ErrNotFound = errors.New("message not found")

// ErrInvalidID message_id 不合法：空、带路径分隔符、`.` 或 `..`。
var ErrInvalidID = errors.New("invalid message_id")

// Summary index.json 的一行：只放摘要，详情按 message_id 回读单条文件。
// create_time 是飞书原格式 "YYYY-MM-DD HH:MM"（分钟精度），字典序即时间序。
type Summary struct {
	MessageID  string `json:"message_id"`
	ChatID     string `json:"chat_id"`
	ChatName   string `json:"chat_name,omitempty"`
	Sender     string `json:"sender"`
	CreateTime string `json:"create_time"`
	MsgType    string `json:"msg_type"`
	Deleted    bool   `json:"deleted"`
}

// Filter 列表过滤条件；空串表示该维度过滤。
type Filter struct {
	ChatID string
	Sender string // 按发送人名字匹配（index 只存名字）
	After  string // create_time 开区间下界
	Before string // create_time 开区间上界
	Limit  int    // <=0 用 DefaultLimit，>MaxLimit 按 MaxLimit 截断
}

// ItemError 上传里被拒的一条：第几条、为什么。
type ItemError struct {
	Index int    `json:"index"`
	Error string `json:"error"`
}

// Store 一个 messages/ 目录的读写。进程内互斥；跨进程并发写的边界见 dev-guide。
type Store struct {
	Dir string
	mu  sync.Mutex
}

// New 建一个目录的存取器；目录在第一次写入时创建。
func New(dir string) *Store { return &Store{Dir: dir} }

func (s *Store) indexPath() string { return filepath.Join(s.Dir, "index.json") }

func (s *Store) messagePath(id string) string { return filepath.Join(s.Dir, id+".json") }

// List 按过滤条件取摘要，create_time 升序（同分按 message_id），再截到 limit。
func (s *Store) List(f Filter) ([]Summary, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	all, err := s.loadIndex()
	if err != nil {
		return nil, err
	}
	out := make([]Summary, 0, len(all))
	for _, item := range all {
		if f.ChatID != "" && item.ChatID != f.ChatID {
			continue
		}
		if f.Sender != "" && item.Sender != f.Sender {
			continue
		}
		if f.After != "" && !(item.CreateTime > f.After) {
			continue
		}
		if f.Before != "" && !(item.CreateTime < f.Before) {
			continue
		}
		out = append(out, item)
	}
	limit := f.Limit
	if limit <= 0 {
		limit = DefaultLimit
	}
	if limit > MaxLimit {
		limit = MaxLimit
	}
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

// Get 读单条消息的完整对象（原样字节）。
func (s *Store) Get(id string) ([]byte, error) {
	if !validID(id) {
		return nil, ErrInvalidID
	}
	data, err := os.ReadFile(s.messagePath(id))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("读消息失败：%w", err)
	}
	return data, nil
}

// PutAll 批量上传：每条按 message_id 覆盖写文件，摘要进索引（同 id 去重）。
// 逐条独立，一条被拒不影响其他条；文件全部写完才写索引。
// 返回（写入条数, 被拒条数, 被拒明细, 索引写入错误）——索引失败时文件已落盘，重传同一批可补索引。
func (s *Store) PutAll(items []json.RawMessage, source string) (int, int, []ItemError, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	list, err := s.loadIndex()
	if err != nil {
		return 0, len(items), nil, err
	}
	now := time.Now().Format(time.RFC3339)
	written, skipped := 0, 0
	var rejected []ItemError
	reject := func(i int, reason string) {
		skipped++
		rejected = append(rejected, ItemError{Index: i, Error: reason})
	}
	for i, item := range items {
		var obj map[string]any
		if err := json.Unmarshal(item, &obj); err != nil || obj == nil {
			reject(i, "不是 JSON 对象")
			continue
		}
		id, _ := obj["message_id"].(string)
		if id == "" {
			reject(i, "缺 message_id")
			continue
		}
		if !validID(id) {
			reject(i, "message_id 不合法（不能带路径分隔符）")
			continue
		}
		obj["_sync"] = map[string]any{"at": now, "from": source}
		data, err := json.MarshalIndent(obj, "", "  ")
		if err != nil {
			reject(i, fmt.Sprintf("序列化失败：%v", err))
			continue
		}
		if err := writeFile(s.messagePath(id), append(data, '\n')); err != nil {
			reject(i, fmt.Sprintf("写文件失败：%v", err))
			continue
		}
		upsert(&list, summarize(obj))
		written++
	}
	if written > 0 {
		if err := s.saveIndex(list); err != nil {
			return written, skipped, rejected, fmt.Errorf("文件已写入，但 index.json 写入失败（重传同一批可补齐）：%w", err)
		}
	}
	if rejected == nil {
		rejected = []ItemError{}
	}
	return written, skipped, rejected, nil
}

// loadIndex 读摘要表；目录还没建过返回空表。
func (s *Store) loadIndex() ([]Summary, error) {
	data, err := os.ReadFile(s.indexPath())
	if err != nil {
		if os.IsNotExist(err) {
			return []Summary{}, nil
		}
		return nil, fmt.Errorf("读 index.json 失败：%w", err)
	}
	var list []Summary
	if err := json.Unmarshal(data, &list); err != nil {
		return nil, fmt.Errorf("index.json 读不通：%w", err)
	}
	if list == nil {
		list = []Summary{}
	}
	sortSummaries(list)
	return list, nil
}

// saveIndex 排序后原子写回（临时文件 + rename）。
func (s *Store) saveIndex(list []Summary) error {
	sortSummaries(list)
	data, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	return writeFile(s.indexPath(), append(data, '\n'))
}

func sortSummaries(list []Summary) {
	sort.SliceStable(list, func(i, j int) bool {
		if list[i].CreateTime != list[j].CreateTime {
			return list[i].CreateTime < list[j].CreateTime
		}
		return list[i].MessageID < list[j].MessageID
	})
}

// upsert 同 id 先删后加，索引不堆重复行。
func upsert(list *[]Summary, s Summary) {
	out := (*list)[:0]
	for _, item := range *list {
		if item.MessageID != s.MessageID {
			out = append(out, item)
		}
	}
	out = append(out, s)
	*list = out
}

// summarize 从消息对象取索引字段；sender 取名字（对象取 name，字符串原样）。
func summarize(obj map[string]any) Summary {
	summary := Summary{
		MessageID:  text(obj["message_id"]),
		ChatID:     text(obj["chat_id"]),
		ChatName:   text(obj["chat_name"]),
		CreateTime: text(obj["create_time"]),
		MsgType:    text(obj["msg_type"]),
	}
	if deleted, ok := obj["deleted"].(bool); ok {
		summary.Deleted = deleted
	}
	switch sender := obj["sender"].(type) {
	case string:
		summary.Sender = sender
	case map[string]any:
		summary.Sender = text(sender["name"])
	}
	return summary
}

func text(v any) string {
	s, _ := v.(string)
	return s
}

// validID 文件名安全：不能空、不能带分隔符、不能是目录名。
func validID(id string) bool {
	return id != "" && id != "." && id != ".." && !strings.ContainsAny(id, `/\`) && !strings.ContainsRune(id, 0)
}

// writeFile 建父目录、写临时文件再 rename——读者要么看到旧文件要么看到新文件。
func writeFile(path string, data []byte) error {
	if dir := filepath.Dir(path); dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
