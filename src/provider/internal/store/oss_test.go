package store

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// mockOSSServer 模拟阿里云 OSS：校验签名头并保存对象（后台桶 bucket）。
// 404 返回 OSS 规范错误 XML（<Error><Code>NoSuchKey</Code>…），SDK 才能解析为
// oss.ServiceError（StatusCode=404）→ 存储层映射 ErrNotFound。
// 对齐 qtcloud-course provider 的 oss_test mock 模式。
func mockOSSServer(t *testing.T) (*httptest.Server, *sync.Map) {
	t.Helper()
	objects := &sync.Map{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		if !strings.HasPrefix(auth, "OSS AKID:") {
			t.Errorf("missing/invalid Authorization header: %q", auth)
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		key := strings.TrimPrefix(r.URL.Path, "/bucket/")
		switch r.Method {
		case http.MethodGet:
			v, ok := objects.Load(key)
			if !ok {
				writeOSSError(w, http.StatusNotFound, "NoSuchKey")
				return
			}
			_, _ = w.Write(v.([]byte))
		case http.MethodPut:
			data, err := io.ReadAll(r.Body)
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			objects.Store(key, data)
			_, _ = w.Write([]byte("{}"))
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	}))
	t.Cleanup(srv.Close)
	return srv, objects
}

// writeOSSError 写 OSS 规范错误响应（XML + 状态码），SDK 可解析为 oss.ServiceError。
func writeOSSError(w http.ResponseWriter, status int, code string) {
	w.Header().Set("Content-Type", "application/xml")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, `<?xml version="1.0" encoding="UTF-8"?>
<Error>
  <Code>`+code+`</Code>
  <Message>mock oss error</Message>
  <RequestId>mock-request</RequestId>
  <HostId>mock</HostId>
</Error>`)
}

func newMockOSS(t *testing.T) (*OSS, *sync.Map) {
	t.Helper()
	srv, objects := mockOSSServer(t)
	backend, err := NewOSS(OSSConfig{
		Endpoint:        srv.URL,
		Bucket:          "bucket",
		AccessKeyID:     "AKID",
		AccessKeySecret: "SECRET",
	})
	if err != nil {
		t.Fatal(err)
	}
	return backend, objects
}

func TestOSSPutGetRoundTrip(t *testing.T) {
	backend, objects := newMockOSS(t)
	ctx := context.Background()

	payload := []byte(`{"message_id":"om_1"}`)
	if err := backend.Put(ctx, "om_1.json", payload); err != nil {
		t.Fatalf("Put: %v", err)
	}
	if _, ok := objects.Load("om_1.json"); !ok {
		t.Fatal("对象未写入 mock OSS")
	}

	got, err := backend.Get(ctx, "om_1.json")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if string(got) != string(payload) {
		t.Fatalf("got %q, want %q", got, payload)
	}
}

func TestOSSGetNotFound(t *testing.T) {
	backend, _ := newMockOSS(t)
	_, err := backend.Get(context.Background(), "missing.json")
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
}

// TestStoreOverOSSBackend 消息层跨后端一致：同一套 List/Get/PutAll 走 OSS 后端，
// 对象 key 与本地文件布局一一对应（<message_id>.json + index.json）。
func TestStoreOverOSSBackend(t *testing.T) {
	backend, objects := newMockOSS(t)
	st := NewWithBackend(backend)

	written, skipped, rejected, err := st.PutAll([]json.RawMessage{}, "test") // 空批不该写
	_ = written
	_ = skipped
	_ = rejected
	if err != nil {
		t.Fatalf("空批 PutAll 不该报错: %v", err)
	}

	written, skipped, rejected, err = st.PutAll(
		[]json.RawMessage{item("om_oss_1", "oc_chat", "张果", "2026-12-04 10:00")},
		"provider api",
	)
	if err != nil || written != 1 || skipped != 0 || len(rejected) != 0 {
		t.Fatalf("PutAll: written=%d skipped=%d rejected=%v err=%v", written, skipped, rejected, err)
	}
	if _, ok := objects.Load("om_oss_1.json"); !ok {
		t.Fatal("消息对象未写入 mock OSS")
	}
	if _, ok := objects.Load("index.json"); !ok {
		t.Fatal("摘要表未写入 mock OSS")
	}

	got, err := st.Get("om_oss_1")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if !strings.Contains(string(got), `"from": "provider api"`) {
		t.Fatalf("_sync 记账没写进对象: %s", got)
	}

	summaries, err := st.List(Filter{ChatID: "oc_chat"})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(summaries) != 1 || summaries[0].MessageID != "om_oss_1" {
		t.Fatalf("List 结果不对: %+v", summaries)
	}
}
