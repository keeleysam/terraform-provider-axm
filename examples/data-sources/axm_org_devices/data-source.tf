data "axm_org_devices" "all" {}

output "all" {
  value = data.axm_org_devices.all
}
