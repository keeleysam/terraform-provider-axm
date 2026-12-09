terraform {
  required_version = ">= 1.14"
}

# Every setting can also come from an AXM_* environment variable, and the credentials can be ephemeral values (for example from an ephemeral secrets manager resource). See the Authentication guide.
provider "axm" {
  client_id   = "BUSINESSAPI.abcdef12-3456-4789-abcd-ef1234567890"
  key_id      = "98765432-dcba-4321-9876-543210fedcba"
  private_key = file("/path/to/private_key.pem")
  scope       = "business.api"
}
