# qtcloud-feishu-provider

量潮飞书云的 provider：本地飞书消息镜像的 HTTP 读写层。读写 CLI 拉取器落盘的同一个 `messages/` 目录，不调 `lark-cli`、不调飞书 API，无独立存储。

## 运行

```bash
LISTEN_ADDR=:8080 MIRROR_DIR=$HOME/.local/share/qtcloud-feishu \
go run ./cmd/server
```

| 变量 | 说明 | 缺省 |
|------|------|------|
| `LISTEN_ADDR` | 监听地址 | `:8080` |
| `MIRROR_DIR` | 镜像根（内含 `messages/`），绝对路径 | `$XDG_DATA_HOME/qtcloud-feishu` |
| `XDG_DATA_HOME` | 数据根，绝对路径 | `$HOME/.local/share` |

## 接口

| 方法 | 路径 | 说明 |
|------|------|------|
| GET | `/messages` | 摘要列表：`chat_id` / `sender` / `after` / `before` / `limit` 过滤，`create_time` 升序 |
| GET | `/messages/{message_id}` | 单条完整对象（lark-cli 字段原样 + `_sync` 记账） |
| POST | `/messages` | 按 `message_id` 覆盖上传，逐条独立计数 |
| GET | `/healthz` | 健康检查，返回纯文本 ok |

## 文档

- 使用说明：[../../docs/user-guide/provider.md](../../docs/user-guide/provider.md)
- 接口清单：[../../docs/api-references/provider.md](../../docs/api-references/provider.md)
- 设计决策：[../../docs/dev-guide/provider.md](../../docs/dev-guide/provider.md)

## 验收

```bash
gofmt -l .
go vet ./...
go test ./...
```
