// qtcloud-feishu provider：本地飞书消息镜像的 HTTP 读写层。
package main

import (
	"log"
	"net/http"

	"github.com/quanttide/qtcloud-feishu-provider/internal/config"
	"github.com/quanttide/qtcloud-feishu-provider/internal/handler"
	"github.com/quanttide/qtcloud-feishu-provider/internal/store"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("配置错误：%v", err)
	}
	mux := buildRouter(cfg)
	log.Printf("qtcloud-feishu-provider listening on %s (messages=%s)", cfg.Addr, cfg.Dir)
	if err := http.ListenAndServe(cfg.Addr, mux); err != nil {
		log.Fatalf("server error: %v", err)
	}
}

// buildRouter 组装路由。本服务不调 lark-cli、不调飞书 API：读写本地 messages/ 目录，
// 数据由 CLI 拉取器或 POST /messages 上传进来。
func buildRouter(cfg *config.Config) *http.ServeMux {
	messages := handler.New(store.New(cfg.Dir))
	mux := http.NewServeMux()

	mux.HandleFunc("GET /messages", messages.List)
	mux.HandleFunc("GET /messages/{id}", messages.Get)
	mux.HandleFunc("POST /messages", messages.Upload)

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("ok\n"))
	})
	return mux
}
