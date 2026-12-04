// Package config 集中化环境变量配置：监听地址、镜像目录与存储后端。
package config

import (
	"fmt"
	"os"
	"path/filepath"
)

// Config 是服务端全部配置。存储后端二选一：本地 messages/ 目录（缺省）或 OSS 桶
// （QTCLOUD_FEISHU_STORE=oss，连接参数 QTCLOUD_OSS_*，对齐 qtcloud-course provider 惯例）。
type Config struct {
	Addr string // 监听地址，默认 ":8080"
	Dir  string // messages/ 目录（镜像根下的 messages/；Store=oss 时不使用）
	// Store 存储后端：file（缺省，本地开发）| oss（生产）。
	Store string
	// OSS 配置（Store=oss 时必填，QTCLOUD_OSS_* 前缀，对齐 qtcloud-course）。
	OSSEndpoint        string
	OSSBucket          string
	OSSAccessKeyID     string
	OSSAccessKeySecret string
}

// Load 从环境变量加载配置。
//
// 目录规则与 CLI 的 paths.rs 一致：MIRROR_DIR 给了绝对路径就当镜像根；
// 否则 XDG_DATA_HOME 绝对路径有效，没设或相对路径当没设，落到 $HOME/.local/share；
// HOME 也没有就报错，不猜。
func Load() (*Config, error) {
	dir, err := MessagesDir()
	if err != nil {
		return nil, err
	}
	return &Config{
		Addr:               getEnv("LISTEN_ADDR", ":8080"),
		Dir:                dir,
		Store:              getEnv("QTCLOUD_FEISHU_STORE", "file"),
		OSSEndpoint:        os.Getenv("QTCLOUD_OSS_ENDPOINT"),
		OSSBucket:          os.Getenv("QTCLOUD_OSS_BUCKET"),
		OSSAccessKeyID:     os.Getenv("QTCLOUD_OSS_ACCESS_KEY_ID"),
		OSSAccessKeySecret: os.Getenv("QTCLOUD_OSS_ACCESS_KEY_SECRET"),
	}, nil
}

// MessagesDir messages/ 目录在哪（镜像根 = 上级）。
func MessagesDir() (string, error) {
	if v := os.Getenv("MIRROR_DIR"); v != "" && filepath.IsAbs(v) {
		return filepath.Join(v, "messages"), nil
	}
	base := os.Getenv("XDG_DATA_HOME")
	if base == "" || !filepath.IsAbs(base) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("MIRROR_DIR、XDG_DATA_HOME 与 HOME 都定不出镜像目录：%w", err)
		}
		base = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(base, "qtcloud-feishu", "messages"), nil
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
