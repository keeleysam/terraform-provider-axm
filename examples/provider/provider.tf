terraform {
  required_version = ">= 1.14"
}

# The credentials come from the AXM_CLIENT_ID, AXM_KEY_ID and AXM_PRIVATE_KEY environment variables, so nothing secret is written in the configuration. See the Authentication and Configuration guide for the other ways to pass them.
provider "axm" {
  scope = "business.api"
}
