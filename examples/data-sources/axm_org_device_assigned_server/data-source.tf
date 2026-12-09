data "axm_org_device_assigned_server" "example" {
  device_id = "GX7N12345XYZ"
}

output "assigned_server" {
  value = data.axm_org_device_assigned_server.example
}
