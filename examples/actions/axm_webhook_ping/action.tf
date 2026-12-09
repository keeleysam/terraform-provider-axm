variable "webhook_secret" {
  type      = string
  ephemeral = true
}

# Ping the webhook whenever Terraform creates or changes it. The action only checks that Apple accepted the ping; check the delivery with the axm_webhook_deliveries data source.
resource "axm_webhook" "device_changes" {
  name              = "Device change notifications"
  event_types       = ["ORG_DEVICE_ATTRIBUTE_CHANGED"]
  secret_wo         = var.webhook_secret
  secret_wo_version = 1
  url               = "https://example.com/webhooks/apple"

  lifecycle {
    action_trigger {
      events  = [after_create, after_update]
      actions = [action.axm_webhook_ping.device_changes]
    }
  }
}

# Or ping it on demand: terraform apply -invoke=action.axm_webhook_ping.device_changes
action "axm_webhook_ping" "device_changes" {
  config {
    webhook_id = axm_webhook.device_changes.id
  }
}
