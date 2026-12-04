output "oss_bucket" {
  description = "provider 运行时消息镜像 OSS 桶名（QTCLOUD_OSS_BUCKET）"
  value       = alicloud_oss_bucket.messages.bucket
}

output "oss_endpoint" {
  description = "OSS Endpoint（QTCLOUD_OSS_ENDPOINT）"
  value       = "oss-${var.region}.aliyuncs.com"
}
