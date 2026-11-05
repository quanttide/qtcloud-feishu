package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/quanttide/qtcloud-feishu-provider/internal/store"
)

// newMux 一个临时目录上的三个路由。
func newMux(t *testing.T) *http.ServeMux {
	t.Helper()
	h := New(store.New(filepath.Join(t.TempDir(), "messages")))
	mux := http.NewServeMux()
	mux.HandleFunc("GET /messages", h.List)
	mux.HandleFunc("GET /messages/{id}", h.Get)
	mux.HandleFunc("POST /messages", h.Upload)
	return mux
}

func request(t *testing.T, mux *http.ServeMux, method, target, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

const sample = `{"messages":[{"message_id":"om_1","chat_id":"oc_a","chat_name":"量潮科技",
 "content":"招聘公告发了吗","create_time":"2026-11-02 20:27","msg_type":"text",
 "sender":{"id":"ou_zh3","name":"张果"}}]}`

func TestUploadThenListThenGet(t *testing.T) {
	mux := newMux(t)

	up := request(t, mux, "POST", "/messages", sample)
	if up.Code != http.StatusOK {
		t.Fatalf("上传应 200，实际 %d：%s", up.Code, up.Body.String())
	}
	var result struct {
		Written int               `json:"written"`
		Skipped int               `json:"skipped"`
		Errors  []store.ItemError `json:"errors"`
	}
	if err := json.Unmarshal(up.Body.Bytes(), &result); err != nil {
		t.Fatalf("响应不是 JSON：%v", err)
	}
	if result.Written != 1 || result.Skipped != 0 || len(result.Errors) != 0 {
		t.Fatalf("上传计数不对：%+v", result)
	}

	list := request(t, mux, "GET", "/messages", "")
	if list.Code != http.StatusOK {
		t.Fatalf("列表应 200，实际 %d", list.Code)
	}
	var page struct {
		Items []store.Summary `json:"items"`
	}
	if err := json.Unmarshal(list.Body.Bytes(), &page); err != nil {
		t.Fatalf("列表不是 JSON：%v", err)
	}
	if len(page.Items) != 1 || page.Items[0].Sender != "张果" {
		t.Fatalf("列表摘要不对：%+v", page.Items)
	}

	one := request(t, mux, "GET", "/messages/om_1", "")
	if one.Code != http.StatusOK || !strings.Contains(one.Body.String(), "招聘公告发了吗") {
		t.Fatalf("单条应 200 且带正文，实际 %d：%s", one.Code, one.Body.String())
	}
}

func TestGetMissingIs404(t *testing.T) {
	mux := newMux(t)
	rec := request(t, mux, "GET", "/messages/om_none", "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("不存在应 404，实际 %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `"error"`) {
		t.Fatalf("错误形态应是 {\"error\":…}：%s", rec.Body.String())
	}
}

func TestUploadValidation(t *testing.T) {
	mux := newMux(t)

	cases := []struct {
		name string
		body string
		want int
	}{
		{"请求体不是对象", `[1,2]`, http.StatusBadRequest},
		{"messages 为空", `{"messages":[]}`, http.StatusBadRequest},
		{"缺 message_id", `{"messages":[{"content":"x"}]}`, http.StatusBadRequest},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := request(t, mux, "POST", "/messages", tc.body)
			if rec.Code != tc.want {
				t.Fatalf("应 %d，实际 %d：%s", tc.want, rec.Code, rec.Body.String())
			}
		})
	}
}

func TestUploadPartialSuccessKeepsGoing(t *testing.T) {
	mux := newMux(t)
	body := `{"messages":[
		{"message_id":"om_1","chat_id":"oc_a","content":"好的","create_time":"2026-11-02 20:27","sender":{"name":"张果"}},
		{"content":"没有 id"},
		{"message_id":"om_2","chat_id":"oc_a","content":"收到","create_time":"2026-11-02 20:28","sender":{"name":"李四"}}
	]}`
	rec := request(t, mux, "POST", "/messages", body)
	if rec.Code != http.StatusOK {
		t.Fatalf("部分成功应 200，实际 %d：%s", rec.Code, rec.Body.String())
	}
	var result struct {
		Written int               `json:"written"`
		Skipped int               `json:"skipped"`
		Errors  []store.ItemError `json:"errors"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.Written != 2 || result.Skipped != 1 || len(result.Errors) != 1 {
		t.Fatalf("逐条独立计数不对：%+v", result)
	}
	if result.Errors[0].Index != 1 || result.Errors[0].Error != "缺 message_id" {
		t.Fatalf("被拒明细不对：%+v", result.Errors[0])
	}
}

func TestListLimitMustBeInteger(t *testing.T) {
	mux := newMux(t)
	rec := request(t, mux, "GET", "/messages?limit=abc", "")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("limit 非整数应 400，实际 %d", rec.Code)
	}
}

func TestListEmptyDirReturnsEmptyItems(t *testing.T) {
	mux := newMux(t)
	rec := request(t, mux, "GET", "/messages", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"items":[]`) {
		t.Fatalf("空目录应回空数组，实际 %d：%s", rec.Code, rec.Body.String())
	}
}
