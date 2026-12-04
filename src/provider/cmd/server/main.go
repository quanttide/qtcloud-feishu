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
	storage := cfg.Dir
	if cfg.Store == "oss" {
		storage = "oss://" + cfg.OSSBucket
	}
	log.Printf("qtcloud-feishu-provider listening on %s (store=%s, messages=%s)", cfg.Addr, cfg.Store, storage)
	if err := http.ListenAndServe(cfg.Addr, mux); err != nil {
		log.Fatalf("server error: %v", err)
	}
}

// buildRouter 组装路由。本服务不调 lark-cli、不调飞书 API：存储后端由 QTCLOUD_FEISHU_STORE
// 决定（缺省本地 messages/ 目录，oss 时读写 QTCLOUD_OSS_BUCKET 桶），数据由 CLI 或 POST /messages 上传进来。
func buildRouter(cfg *config.Config) *http.ServeMux {
	var messages *handler.Messages
	switch cfg.Store {
	case "oss":
		backend, err := store.NewOSS(store.OSSConfig{
			Endpoint:        cfg.OSSEndpoint,
			Bucket:          cfg.OSSBucket,
			AccessKeyID:     cfg.OSSAccessKeyID,
			AccessKeySecret: cfg.OSSAccessKeySecret,
		})
		if err != nil {
			log.Fatalf("OSS 后端初始化失败：%v", err)
		}
		messages = handler.New(store.NewWithBackend(backend))
	default: // file（缺省，本地开发与测试）
		messages = handler.New(store.New(cfg.Dir))
	}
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
