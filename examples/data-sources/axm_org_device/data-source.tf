data "axm_org_device" "example" {
  id = "GX7N12345XYZ"
}

output "example_device" {
  value = data.axm_org_device.example
}
