variable "region" {
  description = "阿里云地域"
  type        = string
  default     = "cn-hangzhou"
}

variable "environment" {
  description = "环境：dev / prod"
  type        = string
  default     = "prod"
}

variable "oss_bucket_name" {
  description = "provider 运行时消息镜像 OSS 桶（私有，QTCLOUD_OSS_BUCKET；一个消息一个对象 <message_id>.json，摘要表 index.json，与本地 messages/ 同构）"
  type        = string
  default     = "qtcloud-feishu-provider"
}
