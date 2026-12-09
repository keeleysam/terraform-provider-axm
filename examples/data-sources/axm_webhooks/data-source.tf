data "axm_webhooks" "all" {}

output "disabled_webhooks" {
  value = [for webhook in data.axm_webhooks.all.webhooks : webhook.name if !webhook.enabled]
}
