# The MDM server's public key certificate, as PEM text or base64 of a PEM or DER file. With Fleet it is the output of GET /api/v1/fleet/mdm/apple/ab_public_key.
locals {
  mdm_public_key = <<-EOT
    -----BEGIN CERTIFICATE-----
    MIIC+TCCAeGgAwIBAgIUe/aW2cTDPI7l0DmxZmppIFkQqIYwDQYJKoZIhvcNAQEL
    BQAwFjEUMBIGA1UEAwwLZXhhbXBsZS1tZG0wHhcNMjYxMjA5MDcwNzAxWhcNMzYx
    MjA2MDcwNzAxWjAWMRQwEgYDVQQDDAtleGFtcGxlLW1kbTCCASIwDQYJKoZIhvcN
    AQEBBQADggEPADCCAQoCggEBAOTf7TETR85pL7mTT8L1CM8huNhVGZmkoDrZI6D9
    dNt8YUfD8m2QCuZHJ6aCCjEQuBUx60Ns73kbKz9WyZ2vot/Hfau6CdcCXVp5D1xx
    aHVJtnbHRCDvyN8zdnAwRwttNj54GejKm1KPkb0ZuAnh626UhFEimnebJFDyWyq5
    vyaFflAG4i8Qt8YU4MU+4U+KuIUJDhMHd9YUoe5s8pSewjXKCCK2Av/C21LmsV9a
    OEKVdeRDwtj8pUuOQMIrHihiUbdZBGGfvF/K4d1UxfCTL+tp+yoVedd5EzmBza/H
    d/HuDfXL7lIXE5grridv1CzdYzHKZlz+o3rbgCOhoTbqc4MCAwEAAaM/MD0wHQYD
    VR0OBBYEFIrNhObSbKb0cBbw5hka7ENN9afVMA8GA1UdEwEB/wQFMAMBAf8wCwYD
    VR0PBAQDAgWgMA0GCSqGSIb3DQEBCwUAA4IBAQCEtWpZulzuyqDGPejelXy5zPPf
    8jG+rq0zAZSka6uzsiHYB2hdZXLsMNhI8re+pTnVEmKOeJ96LAn4/CouXGqwoxlq
    azHOd/xyx96Ym0E1LSVVhH3E371fbChDNROP5zNE7EIS7II0vmGPRlUQDXQt46I9
    DHiOb//bXgnv95OYwz6ASKqg6zMSYl/s3+SKIcrCiuHjkUcqvF5BJtq3FjDTx3Xx
    7fRZqj1NO+ckmaZ0ijhiqpvH/81bdJruD12giNDKuN62HBpKIPrCi2EAJCKq0dxk
    njCSqYgnnUip/KmJBDKHvJ/YfmCVOYqr36Smd6KkeFKQPZjEWQQnAHtyyfNu
    -----END CERTIFICATE-----
  EOT
}

resource "axm_mdm_server" "example" {
  server_name = "Fleet - Production"

  server_certificate_wo   = local.mdm_public_key
  server_certificate_name = "PublicKey.pem"
  # Changing the version sends the certificate again, which invalidates the server's current ADE token.
  server_certificate_wo_version = 1

  enable_mdm_disown_flag = false

  # Leave this out to leave the server's default device types alone.
  default_product_families = ["MAC"]
}
