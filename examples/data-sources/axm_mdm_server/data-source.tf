data "axm_mdm_server" "example" {
  id = "3983DD69413741B2AD47D42E60169DC0"
}

output "mdm_server" {
  value = {
    name                     = data.axm_mdm_server.example.server_name
    status                   = data.axm_mdm_server.example.status
    default_product_families = data.axm_mdm_server.example.default_product_families
  }
}
