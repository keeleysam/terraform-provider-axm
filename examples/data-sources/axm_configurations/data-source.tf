data "axm_configurations" "all" {}

# Only custom setting Configurations can be managed with axm_configuration; the other types are read-only.
output "custom_setting_names" {
  value = [for configuration in data.axm_configurations.all.configurations : configuration.name if configuration.configuration_type == "CUSTOM_SETTING"]
}
