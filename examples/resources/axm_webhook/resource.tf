# An ephemeral variable keeps the secret out of saved plan files. secret_wo is write-only, so it is never stored in state.
variable "webhook_secret" {
  type      = string
  ephemeral = true
}

resource "axm_webhook" "device_changes" {
  name              = "Device change notifications"
  event_types       = ["ORG_DEVICE_ATTRIBUTE_CHANGED", "ORG_DEVICE_RELATIONSHIP_ASSIGNED_SERVER_CHANGED"]
  url               = "https://example.com/webhooks/apple"
  secret_wo         = var.webhook_secret
  secret_wo_version = 1 # Change this to send a new secret.
}
