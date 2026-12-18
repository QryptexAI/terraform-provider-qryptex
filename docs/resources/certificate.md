---
page_title: "qryptex_certificate Resource - qryptex"
description: |-
  Issues a certificate and renews it on the first apply inside the renewal window.
---

# qryptex_certificate (Resource)

- **Create:** the provider makes the private key, sends a CSR and stores the certificate.
- **Renew:** the first `apply` within `renew_before` of expiry renews it in place, with the
  same key, names and profile. The old certificate stays valid until it expires.
- **Destroy:** revokes it (reason: cessation of operation). Set `revoke_on_destroy = false`
  to keep it valid.
- **Replace:** changing the profile, names or key type makes a new certificate. Add
  `lifecycle { create_before_destroy = true }` to issue the new one before the old is revoked.
- **Revoked outside Terraform:** it is dropped from the state, and the next `apply` issues a
  new one.
- **Private key:** kept in the state, marked sensitive. Protect the state, or give `csr_pem`
  (a CSR made elsewhere) to keep the key out of Terraform.

## Example

```terraform
resource "qryptex_certificate" "www" {
  profile_id   = data.qryptex_profile.web.id
  common_name  = "www.example.com"
  sans         = ["www.example.com", "example.com"]
  key_type     = "EC_P256"
  renew_before = "30d"

  lifecycle {
    create_before_destroy = true
  }
}
```

## Schema

### Required

- `profile_id` (String) The certificate profile.
- `common_name` (String)

### Optional

- `sans` (List of String) DNS names, IP or email addresses. Default: the common name.
- `key_type` (String) `EC_P256` (default), `EC_P384`, `RSA_2048`, `RSA_3072`, `RSA_4096`,
  `ED25519`, `ML_DSA_44`, `ML_DSA_65`, `ML_DSA_87`.
- `csr_pem` (String) Your own CSR instead of a generated key.
- `sub_ca_id` (String) Issue from this sub-CA.
- `renew_before` (String) `30d` (default), or a duration such as `720h`.
- `revoke_on_destroy` (Boolean) Default `true`.

### Read-only

- `id`, `serial_number`, `certificate_pem`, `chain_pem`, `private_key_pem` (Sensitive),
  `not_before`, `not_after`, `status`.
