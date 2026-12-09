data "axm_org_device_assigned_server" "example" {
  device_id = "GX7N12345XYZ"
}

# Null when the device is not assigned to a server, and expected to be null as well when Apple does not know the serial number.
output "assigned_server_name" {
  value = data.axm_org_device_assigned_server.example.server_name
}
