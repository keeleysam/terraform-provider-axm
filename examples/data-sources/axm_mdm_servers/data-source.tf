data "axm_mdm_servers" "all" {}

output "all_mdm_servers" {
  value = data.axm_mdm_servers.all
}
