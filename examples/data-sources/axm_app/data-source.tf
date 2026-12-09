# Xcode, by its App Store ID.
data "axm_app" "xcode" {
  id = "497799835"
}

output "xcode" {
  value = {
    name         = data.axm_app.xcode.name
    bundle_id    = data.axm_app.xcode.bundle_id
    supported_os = data.axm_app.xcode.supported_os
  }
}
