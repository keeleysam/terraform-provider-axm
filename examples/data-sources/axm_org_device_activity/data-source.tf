data "axm_org_device_activity" "example" {
  id = "84d7f133-b4a4-41be-ad0a-c2e4e53ea624"
}

output "activity_status" {
  value = {
    status     = data.axm_org_device_activity.example.status
    sub_status = data.axm_org_device_activity.example.sub_status
  }
}
