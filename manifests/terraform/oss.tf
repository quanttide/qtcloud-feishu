# ============================================================
# provider 运行时 OSS 桶：飞书消息镜像（私有）
# 持久化方案：一个消息一个对象（<message_id>.json）+ 一张摘要表（index.json）——
# 与本地 messages/ 目录同构（见 src/provider/internal/store），运行时经
# QTCLOUD_OSS_* 环境变量注入（对齐 qtcloud-course provider 惯例）。
# ============================================================

resource "alicloud_oss_bucket" "messages" {
  bucket = var.oss_bucket_name

  tags = {
    App         = "qtcloud-feishu-provider"
    Environment = var.environment
  }
}
