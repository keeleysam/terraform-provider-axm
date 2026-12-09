# Find failed deliveries with the axm_webhook_deliveries data source, then send one again:
#   terraform apply                      # reads the data source; see the failed_delivery_ids output
#   terraform apply -invoke=action.axm_webhook_redelivery.retry -var delivery_id=<id>
variable "webhook_id" {
  type        = string
  description = "The webhook whose deliveries to list, for example axm_webhook.device_changes.id."
}

variable "delivery_id" {
  type        = string
  default     = null
  description = "The ID of the failed delivery to send again. Needed only when invoking the action."
}

data "axm_webhook_deliveries" "failed" {
  webhook_id     = var.webhook_id
  delivery_state = "FAILED"
}

output "failed_delivery_ids" {
  value = data.axm_webhook_deliveries.failed.deliveries[*].id
}

action "axm_webhook_redelivery" "retry" {
  config {
    delivery_id = var.delivery_id
  }
}
