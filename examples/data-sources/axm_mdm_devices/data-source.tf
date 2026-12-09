data "axm_mdm_devices" "all" {}

output "all" {
  value = data.axm_mdm_devices.all
}
