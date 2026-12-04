// Package store 消息镜像的落盘读写：`<message_id>.json` 一个消息一个对象，
// `index.json` 一张摘要表；介质由 [Backend] 决定（缺省本地 messages/ 目录，生产可换 OSS）。
//
// 两条规矩：
//
//  1. 对象是事实源，索引是派生数据——索引坏了可以按对象重建，反过来不行；
//  2. 写入按 `message_id` 覆盖，重复上传不产生副本；字段原样保存，本层不改名不转格式。
package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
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

// Store 一个消息镜像的读写，落盘走 [Backend]：缺省本地文件，生产（QTCLOUD_FEISHU_STORE=oss）换 OSS。
// 进程内互斥；跨进程并发写的边界见 dev-guide。
type Store struct {
	backend Backend
	mu      sync.Mutex
}

// New 建一个本地文件后端的存取器；目录在第一次写入时创建。
func New(dir string) *Store { return NewWithBackend(NewFileBackend(dir)) }

// NewWithBackend 用指定后端建存取器（OSS 生产后端与测试用）。
func NewWithBackend(backend Backend) *Store { return &Store{backend: backend} }

// indexKey 摘要表的对象 key。
const indexKey = "index.json"

// messageKey 单条消息的对象 key（与本地文件名一一对应）。
func messageKey(id string) string { return id + ".json" }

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
	data, err := s.backend.Get(context.Background(), messageKey(id))
	if err != nil {
		if errors.Is(err, ErrNotFound) {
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
		if err := s.backend.Put(context.Background(), messageKey(id), append(data, '\n')); err != nil {
			reject(i, fmt.Sprintf("写对象失败：%v", err))
			continue
		}
		upsert(&list, summarize(obj))
		written++
	}
	if written > 0 {
		if err := s.saveIndex(list); err != nil {
			return written, skipped, rejected, fmt.Errorf("对象已写入，但 index.json 写入失败（重传同一批可补齐）：%w", err)
		}
	}
	if rejected == nil {
		rejected = []ItemError{}
	}
	return written, skipped, rejected, nil
}

// loadIndex 读摘要表；对象还没建过返回空表。
func (s *Store) loadIndex() ([]Summary, error) {
	data, err := s.backend.Get(context.Background(), indexKey)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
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

// saveIndex 排序后写回（覆盖语义；原子性由后端保证：文件后端 rename、OSS 覆盖写）。
func (s *Store) saveIndex(list []Summary) error {
	sortSummaries(list)
	data, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	return s.backend.Put(context.Background(), indexKey, append(data, '\n'))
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

// writeFile（文件后端用）见 backend.go。
