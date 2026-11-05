// Package config 集中化环境变量配置：监听地址与镜像目录。
package config

import (
	"fmt"
	"os"
	"path/filepath"
)

// Config 是服务端全部配置。本服务无独立存储，读写本地 messages/ 目录。
type Config struct {
	Addr string // 监听地址，默认 ":8080"
	Dir  string // messages/ 目录（镜像根下的 messages/）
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
		Addr: getEnv("LISTEN_ADDR", ":8080"),
		Dir:  dir,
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
