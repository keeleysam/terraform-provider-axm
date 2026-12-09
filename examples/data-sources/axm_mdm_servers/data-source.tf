data "axm_mdm_servers" "all" {}

# Server names mapped to IDs, for example to look up the server a device should be assigned to.
output "mdm_server_ids_by_name" {
  value = { for server in data.axm_mdm_servers.all.servers : server.server_name => server.id }
}

# Servers you added that have never connected to Apple. Apple's own APPLE_MDM and APPLE_CONFIGURATOR servers are left out because they show no connection either.
output "servers_that_never_connected" {
  value = [for server in data.axm_mdm_servers.all.servers : server.server_name if server.server_type == "MDM" && server.last_connected_date_time == null]
}
