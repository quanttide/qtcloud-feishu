# 量潮飞书云

飞书适配的可部署应用。

## 结构

| 路径 | 说明 |
|------|------|
| `src/cli/` | 命令行工具（Rust，命令 `qtcloud-feishu`） |
| `src/provider/` | provider（Go）：本地消息镜像的 HTTP 读写层，读写 CLI 落盘的 `messages/` |
| `src/studio/` | 工作台（Flutter，web 静态产物；与 CLI 共用文件契约） |

