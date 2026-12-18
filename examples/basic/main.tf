terraform {
  required_providers {
    qryptex = { source = "qryptexai/qryptex" }
  }
}

# QRYPTEX_URL and QRYPTEX_API_KEY come from the environment.
provider "qryptex" {}

resource "qryptex_certificate_profile" "web" {
  name           = "web-servers"
  key_usages     = ["digitalSignature"]
  ext_key_usages = ["serverAuth"]
  validity_days  = 90
}

resource "qryptex_certificate" "www" {
  profile_id   = qryptex_certificate_profile.web.id
  common_name  = "www.example.com"
  sans         = ["www.example.com", "example.com"]
  key_type     = "EC_P256"
  renew_before = "30d"
}

# Write the files a web server reads.
resource "local_sensitive_file" "key" {
  content         = qryptex_certificate.www.private_key_pem
  filename        = "${path.module}/tls/www.key"
  file_permission = "0600"
}

resource "local_file" "chain" {
  content  = qryptex_certificate.www.chain_pem
  filename = "${path.module}/tls/www.chain.pem"
}
