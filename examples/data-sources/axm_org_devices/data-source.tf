# Every device in the organization.
data "axm_org_devices" "all" {}

output "all" {
  value = data.axm_org_devices.all
}

# Filters combine with AND. This returns the unassigned iPads added since the start of 2025.
data "axm_org_devices" "new_unassigned_ipads" {
  product_family = ["iPad"]
  status         = ["UNASSIGNED"]

  added_to_org_date_time = {
    gte = "2025-01-01T00:00:00Z"
  }
}

# Several values match with OR. This returns iPhones and iPads.
data "axm_org_devices" "phones_and_tablets" {
  product_family = ["iPhone", "iPad"]
}

# Devices from reseller orders placed in a window.
data "axm_org_devices" "reseller_q1" {
  purchase_source_type = ["RESELLER"]

  order_date_time = {
    gte = "2025-01-01T00:00:00Z"
    lt  = "2025-04-01T00:00:00Z"
  }
}
