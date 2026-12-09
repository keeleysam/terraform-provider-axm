variable "webhook_id" {
  type        = string
  description = "The webhook whose deliveries to list, for example axm_webhook.device_changes.id."
}

# Failed deliveries created on 1 November 2026, with the event each one sent.
data "axm_webhook_deliveries" "failed" {
  webhook_id                    = var.webhook_id
  delivery_state                = "FAILED"
  created_date_time_at_or_after = "2026-11-01T00:00:00Z"
  created_date_time_at_before   = "2026-11-02T00:00:00Z"
  include_event                 = true
}

output "failed_deliveries" {
  value = [for delivery in data.axm_webhook_deliveries.failed.deliveries : {
    id          = delivery.id
    event_type  = delivery.event.event_type
    http_status = delivery.response_http_status_code
    error       = delivery.error_message
  }]
}
