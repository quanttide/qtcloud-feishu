package main

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/quanttide/qtcloud-feishu-provider/internal/config"
)

func TestRouterServesContract(t *testing.T) {
	cfg := &config.Config{Addr: ":0", Dir: t.TempDir()}
	mux := buildRouter(cfg)

	cases := []struct {
		method string
		path   string
		want   int
	}{
		{"GET", "/healthz", http.StatusOK},
		{"GET", "/messages", http.StatusOK},
		{"GET", "/messages/om_x", http.StatusNotFound}, // 空目录
		{"POST", "/messages", http.StatusBadRequest},   // 空 body
		{"PUT", "/messages", http.StatusMethodNotAllowed},
	}
	for _, tc := range cases {
		req := httptest.NewRequest(tc.method, tc.path, nil)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != tc.want {
			t.Errorf("%s %s 应 %d，实际 %d", tc.method, tc.path, tc.want, rec.Code)
		}
	}
}
