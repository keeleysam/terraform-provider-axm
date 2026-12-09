# Look up a package's ID by name, then read it.
data "axm_packages" "all" {}

data "axm_package" "agent" {
  id = one([for package in data.axm_packages.all.packages : package.id if package.name == "Monitoring Agent"])
}

output "agent_package" {
  value = {
    version    = data.axm_package.agent.version
    bundle_ids = data.axm_package.agent.bundle_ids
  }
}
