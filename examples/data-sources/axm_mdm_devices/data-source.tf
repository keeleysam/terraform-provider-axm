# Every device enrolled in Apple's built-in device management.
data "axm_mdm_devices" "all" {}

output "all" {
  value = data.axm_mdm_devices.all
}

# Filters combine with AND. This returns supervised Apple silicon Macs on macOS 15 or later.
data "axm_mdm_devices" "current_macs" {
  platform         = ["PLATFORM_MACOS"]
  is_supervised    = true
  is_apple_silicon = true

  os_version_range = {
    gte = "15.0"
  }
}

# Several values match with OR. This returns iPhones and iPads that checked in this year.
data "axm_mdm_devices" "active_phones_and_tablets" {
  product_family = ["PRODUCT_FAMILY_IPHONE", "PRODUCT_FAMILY_IPAD"]

  last_check_in = {
    gte = "2025-01-01T00:00:00Z"
  }
}

# Devices with Safari 17 or older installed that are short of free storage.
data "axm_mdm_devices" "needs_attention" {
  bundle_id = ["com.apple.Safari"]

  app_version_range = {
    lt = "18"
  }

  available_device_capacity_in_bytes = {
    lt = 10000000000
  }
}
