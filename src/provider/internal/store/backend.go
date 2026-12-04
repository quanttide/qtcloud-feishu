package store

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
)

// Backend 是落盘字节读写后端（对齐 qtcloud-course / qtcloud-crowd provider 的 Store 接口）。
//
// key 是镜像内的相对路径（如 `index.json`、`om_x.json`），不带前导斜杠；
// 消息层（messages.go）只认 key，不关心落盘介质。
type Backend interface {
	// Get 读 key 对应对象；不存在时返回 ErrNotFound。
	Get(ctx context.Context, key string) ([]byte, error)
	// Put 写 key 对应对象（覆盖语义）。
	Put(ctx context.Context, key string, data []byte) error
}

// FileBackend 本地文件后端：key 即 messages/ 目录下的文件路径。
// 缺省后端（本地开发与测试）；生产用 [OSS]（QTCLOUD_FEISHU_STORE=oss）。
type FileBackend struct {
	Dir string
}

// NewFileBackend 建一个目录的文件后端；目录在第一次写入时创建。
func NewFileBackend(dir string) *FileBackend { return &FileBackend{Dir: dir} }

// Get 读文件；不存在映射 ErrNotFound（与 OSS 后端同一语义）。
func (f *FileBackend) Get(_ context.Context, key string) ([]byte, error) {
	data, err := os.ReadFile(filepath.Join(f.Dir, key))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("读文件失败：%w", err)
	}
	return data, nil
}

// Put 写文件（临时文件 + rename，读者要么看到旧内容要么看到新内容）。
func (f *FileBackend) Put(_ context.Context, key string, data []byte) error {
	return writeFile(filepath.Join(f.Dir, key), data)
}

// writeFile 建父目录、写临时文件再 rename。
func writeFile(path string, data []byte) error {
	if dir := filepath.Dir(path); dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
