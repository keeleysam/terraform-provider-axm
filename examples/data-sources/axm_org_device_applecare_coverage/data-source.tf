data "axm_org_device_applecare_coverage" "example" {
  id = "GX7N12345XYZ"
}

# A device can have several coverages, such as its Limited Warranty and an AppleCare plan.
output "active_coverage" {
  value = [for coverage in data.axm_org_device_applecare_coverage.example.applecare_coverage_resources : {
    description = coverage.description
    ends        = coverage.end_date_time
  } if coverage.status == "ACTIVE"]
}
