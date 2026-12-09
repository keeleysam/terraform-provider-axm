# The MDM server's public key certificate, as PEM text or base64 of a PEM or DER file, for example file("${path.module}/PublicKey.pem"). With Fleet it is the output of GET /api/v1/fleet/mdm/apple/ab_public_key.
variable "mdm_public_key" {
  type        = string
  description = "PEM text of the MDM server's public key certificate."
}

resource "axm_mdm_server" "example" {
  server_name = "Fleet - Production"

  server_certificate_wo   = var.mdm_public_key
  server_certificate_name = "PublicKey.pem"
  # Changing the version sends the certificate again, which invalidates the server's current ADE token.
  server_certificate_wo_version = 1

  # Leave this out for Apple's default, true.
  enable_mdm_disown_flag = false

  # Leave this out to leave the server's default device types alone.
  default_product_families = ["MAC"]

  # Destroying a server is rarely intended; this makes Terraform refuse to plan it.
  lifecycle {
    prevent_destroy = true
  }
}
