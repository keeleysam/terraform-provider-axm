variable "screensaver_configuration_id" {
  type        = string
  description = "A Configuration to include, for example axm_configuration.screensaver.id."
}

# Apps, packages and Configurations for everyone in a user group. The axm_apps and axm_user_groups data sources list the IDs.
resource "axm_blueprint" "engineering" {
  name        = "Engineering onboarding"
  description = "Standard apps for the engineering team"

  app_ids           = ["361309726"]
  configuration_ids = [var.screensaver_configuration_id]
  user_group_ids    = ["e0484524-fff2-4132-ad29-fe7c6258ce53"]
}

# Adding a device moves it to Apple Business's built-in device management server. Removing it later does not move it back. Only list devices that Apple Business itself should manage.
resource "axm_blueprint" "loaners" {
  name           = "Loaner iPads"
  app_ids        = ["361309726"]
  org_device_ids = ["DMPABCDE1234"]
}
