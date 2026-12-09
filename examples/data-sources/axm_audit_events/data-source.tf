# Devices assigned to an MDM server during one day. Timestamps are UTC.
data "axm_audit_events" "assignments" {
  start_timestamp = "2026-03-01T00:00:00Z"
  end_timestamp   = "2026-03-02T00:00:00Z"
  event_type      = "DEVICE_ASSIGNED_TO_SERVER"
}

output "assignments" {
  value = [for event in data.axm_audit_events.assignments.events : {
    when    = event.event_date_time
    by      = event.actor_name
    device  = event.subject_name
    details = jsondecode(event.event_data_json)
  }]
}
