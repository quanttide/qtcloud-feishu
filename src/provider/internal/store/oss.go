// OSS 后端：阿里云 OSS 实现，使用官方 SDK（对齐 qtcloud-course provider 惯例）。
//
// 运行时配置走环境变量 QTCLOUD_OSS_*（桶名、endpoint、AK/SK，与 course/crowd 共用同一套名字）；
// 选择开关是 QTCLOUD_FEISHU_STORE=oss（缺省 file 走本地目录）。
package store

import (
	"bytes"
	"context"
	"io"
	"strings"

	"github.com/aliyun/aliyun-oss-go-sdk/oss"
)

// OSSConfig 是阿里云 OSS 连接配置（环境变量注入，QTCLOUD_OSS_* 前缀）。
type OSSConfig struct {
	Endpoint        string // 如 oss-cn-hangzhou.aliyuncs.com（带不带 scheme 都行）
	Bucket          string // provider 消息镜像桶（qtcloud-feishu-provider）
	AccessKeyID     string
	AccessKeySecret string
}

// OSS 是阿里云 OSS 后端（生产）：对象 key 与本地 messages/ 的文件路径一一对应。
type OSS struct {
	bucket *oss.Bucket
}

// NewOSS 创建 OSS 后端。
func NewOSS(cfg OSSConfig) (*OSS, error) {
	// 标准化 endpoint（去掉 scheme 前缀）
	endpoint := cfg.Endpoint
	endpoint = strings.TrimPrefix(endpoint, "https://")
	endpoint = strings.TrimPrefix(endpoint, "http://")

	client, err := oss.New(endpoint, cfg.AccessKeyID, cfg.AccessKeySecret)
	if err != nil {
		return nil, err
	}

	bucket, err := client.Bucket(cfg.Bucket)
	if err != nil {
		return nil, err
	}

	return &OSS{bucket: bucket}, nil
}

// Get 读取对象；对象不存在（404）时返回 ErrNotFound。
func (s *OSS) Get(_ context.Context, key string) ([]byte, error) {
	body, err := s.bucket.GetObject(key)
	if err != nil {
		if ossErr, ok := err.(oss.ServiceError); ok && ossErr.StatusCode == 404 {
			return nil, ErrNotFound
		}
		return nil, err
	}
	defer body.Close()
	return io.ReadAll(body)
}

// Put 写入对象（覆盖语义）。
func (s *OSS) Put(_ context.Context, key string, data []byte) error {
	return s.bucket.PutObject(key, bytes.NewReader(data))
}
