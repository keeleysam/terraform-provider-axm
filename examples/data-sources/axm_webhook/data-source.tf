variable "webhook_id" {
  type        = string
  description = "The webhook's ID, for example from axm_webhooks."
}

data "axm_webhook" "example" {
  id = var.webhook_id
}

output "webhook" {
  value = {
    url         = data.axm_webhook.example.url
    enabled     = data.axm_webhook.example.enabled
    event_types = data.axm_webhook.example.event_types
  }
}
