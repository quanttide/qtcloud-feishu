# 量潮飞书云

飞书适配的可部署应用。

## 结构

| 路径 | 说明 |
|------|------|
| `src/cli/` | 命令行工具（Rust，命令 `qtcloud-feishu`）；`import` 设 `QTCLOUD_PROVIDER_URL` 时同批推 provider |
| `src/provider/` | provider（Go）：消息镜像的 HTTP 读写层，存储后端本地 `messages/` 或 OSS 桶（`QTCLOUD_FEISHU_STORE=oss`） |
| `src/studio/` | 工作台（Flutter，web 静态产物；与 CLI 共用文件契约） |
| `manifests/terraform/` | 阿里云 IaC：provider 消息镜像桶 `qtcloud-feishu-provider`（私有，状态在 `quanttide-terraform-state`） |

