# Every webhook. Run with: terraform query
list "axm_webhook" "all" {
  provider = axm
}

list "axm_webhook" "assignment_webhooks" {
  provider = axm

  config {
    # Enabled webhooks that receive assigned-server changes
    enabled    = true
    event_type = "ORG_DEVICE_RELATIONSHIP_ASSIGNED_SERVER_CHANGED"
  }
}
