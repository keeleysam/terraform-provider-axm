data "axm_packages" "all" {}

output "package_ids_by_name" {
  value = { for package in data.axm_packages.all.packages : package.name => package.id }
}
