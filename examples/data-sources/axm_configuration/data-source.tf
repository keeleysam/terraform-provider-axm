# The list leaves out the profile, so look up the Configuration's ID by name and read it on its own.
data "axm_configurations" "all" {}

data "axm_configuration" "screensaver" {
  id = one([for configuration in data.axm_configurations.all.configurations : configuration.id if configuration.name == "Screen Saver"])
}

# The profile can contain secrets, so keep it out of plain output.
output "screensaver_profile" {
  value     = data.axm_configuration.screensaver.configuration_profile
  sensitive = true
}

output "screensaver_platforms" {
  value = data.axm_configuration.screensaver.configured_for_platforms
}
