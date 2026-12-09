# Every device enrolled in Apple's built-in device management.
data "axm_mdm_devices" "all" {}

output "all_serial_numbers" {
  value = data.axm_mdm_devices.all.devices[*].serial_number
}

# Filters combine with AND. This returns supervised Apple silicon Macs on macOS 15 or later (Apple does not document how it orders versions, so check the result).
data "axm_mdm_devices" "current_macs" {
  platform         = "PLATFORM_MACOS"
  is_supervised    = true
  is_apple_silicon = true

  os_version_range = {
    gte = "15.0"
  }
}

# Every filter takes a single value, unlike the set-valued filters of axm_org_devices. This returns iPhones that checked in since the start of 2026.
data "axm_mdm_devices" "active_phones" {
  product_family = "PRODUCT_FAMILY_IPHONE"

  last_check_in = {
    gte = "2026-01-01T00:00:00Z"
  }
}

# Devices with Safari 17 or older installed that are short of free storage.
data "axm_mdm_devices" "needs_attention" {
  bundle_id = "com.apple.Safari"

  app_version_range = {
    lt = "18"
  }

  available_device_capacity_in_bytes = {
    lt = 10000000000
  }
}
