# Every Configuration. Run with: terraform query
list "axm_configuration" "all" {
  provider = axm
}

list "axm_configuration" "screensaver_configurations" {
  provider = axm

  config {
    # Match Configurations whose name contains "Screen Saver". Only CUSTOM_SETTING Configurations can be imported.
    name_contains = "Screen Saver"
  }
}
