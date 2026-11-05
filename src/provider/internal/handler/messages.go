// 消息镜像的三个接口：列表、单条、上传。
package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/quanttide/qtcloud-feishu-provider/internal/store"
)

// 上传记账时给 _sync.from 的来源标记。
const uploadSource = "provider api"

// Messages 读写一个 messages/ 目录。
type Messages struct {
	store *store.Store
}

// New 建处理器。
func New(st *store.Store) *Messages { return &Messages{store: st} }

// List GET /messages：摘要列表，create_time 升序。
func (h *Messages) List(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit := 0
	if raw := q.Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil {
			writeError(w, http.StatusBadRequest, "limit 要是整数")
			return
		}
		limit = n
	}
	items, err := h.store.List(store.Filter{
		ChatID: q.Get("chat_id"),
		Sender: q.Get("sender"),
		After:  q.Get("after"),
		Before: q.Get("before"),
		Limit:  limit,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// Get GET /messages/{message_id}：单条完整对象，原样字节。
func (h *Messages) Get(w http.ResponseWriter, r *http.Request) {
	data, err := h.store.Get(r.PathValue("id"))
	switch {
	case errors.Is(err, store.ErrInvalidID):
		writeError(w, http.StatusBadRequest, "message_id 不合法")
		return
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "not found")
		return
	case err != nil:
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Write(data)
}

// Upload POST /messages：按 message_id 覆盖上传，逐条独立，一条被拒不影响其他条。
func (h *Messages) Upload(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Messages []json.RawMessage `json:"messages"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "请求体要是 {\"messages\":[…]}")
		return
	}
	if len(body.Messages) == 0 {
		writeError(w, http.StatusBadRequest, "messages 不能为空")
		return
	}
	written, skipped, rejected, err := h.store.PutAll(body.Messages, uploadSource)
	if err != nil {
		// 文件已落盘、索引没写上：报 500 并说明重传可补，不假装成功。
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	status := http.StatusOK
	if written == 0 {
		status = http.StatusBadRequest // 一条都没写进去，整批视为没通过
	}
	writeJSON(w, status, map[string]any{
		"written": written,
		"skipped": skipped,
		"errors":  rejected,
	})
}

// writeJSON 统一 JSON 响应。
func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

// writeError 统一错误形态 {"error":"…"}。
func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]any{"error": message})
}
