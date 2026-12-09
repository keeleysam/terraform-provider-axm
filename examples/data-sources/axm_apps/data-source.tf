data "axm_apps" "all" {}

# Bundle IDs mapped to App Store IDs, for example to fill app_ids on an axm_blueprint. This is not a license inventory.
output "app_ids_by_bundle_id" {
  value = { for app in data.axm_apps.all.apps : app.bundle_id => app.id }
}

output "mac_app_names" {
  value = [for app in data.axm_apps.all.apps : app.name if contains(app.supported_os, "SUPPORTED_OS_MACOS")]
}
