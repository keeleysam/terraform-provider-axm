# Every MDM server. Run with: terraform query
list "axm_mdm_server" "all" {
  provider = axm
}

list "axm_mdm_server" "fleet_servers" {
  provider = axm

  config {
    # Only servers whose name includes "Fleet" (case-insensitive)
    server_name_contains = "Fleet"

    server_type = "MDM"
  }
}
