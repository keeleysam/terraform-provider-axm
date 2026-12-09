# Organization devices are looked up by serial number.
data "axm_org_device" "example" {
  id = "GX7N12345XYZ"
}

output "example_device" {
  value = {
    model                = data.axm_org_device.example.device_model
    product_family       = data.axm_org_device.example.product_family
    status               = data.axm_org_device.example.status
    released_from_org_at = data.axm_org_device.example.released_from_org_date_time
  }
}
