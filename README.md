# Terraform provider for the Qryptex PKI

Issue and renew certificates, and manage certificate profiles, in a
[Qryptex PKI](https://qryptex.ai) from Terraform or OpenTofu.

```hcl
terraform {
  required_providers {
    qryptex = { source = "qryptexai/qryptex" }
  }
}

provider "qryptex" {}            # QRYPTEX_URL and QRYPTEX_API_KEY from the environment

resource "qryptex_certificate" "www" {
  profile_id   = qryptex_certificate_profile.web.id
  common_name  = "www.example.com"
  sans         = ["www.example.com", "example.com"]
  renew_before = "30d"
}
```

A full example is in [examples/basic](examples/basic/main.tf).

The provider authenticates with an **API key**. An organization admin makes one under
**Administration → API keys**. Give it the certificate permissions, and the profile
permissions if Terraform manages profiles.

## Resources

**`qryptex_certificate`**
- **Create:** the provider makes the private key, sends a CSR and stores the certificate.
- **Renew:** the first `apply` within `renew_before` of expiry renews it in place, with the
  same key, names and profile. The old certificate stays valid until it expires, so a
  service can switch over without a gap.
- **Destroy:** revokes it (reason: cessation of operation). Set `revoke_on_destroy = false`
  to keep it valid.
- **Replace:** changing the profile, names or key type makes a new certificate. Add
  `lifecycle { create_before_destroy = true }` to issue the new one before the old is
  revoked.
- **Revoked outside Terraform:** the certificate is dropped from the state, and the next
  `apply` issues a new one.
- **Key in the state:** the private key is in the Terraform state, marked sensitive.
  Protect the state, or give `csr_pem` (a CSR made elsewhere) to keep the key out of
  Terraform altogether.

| Argument | |
|---|---|
| `profile_id` | required |
| `common_name` | required |
| `sans` | DNS names, IP or email addresses; default: the common name |
| `key_type` | `EC_P256` (default), `EC_P384`, `RSA_2048`/`3072`/`4096`, `ED25519`, `ML_DSA_44`/`65`/`87` |
| `csr_pem` | your own CSR instead of a generated key |
| `sub_ca_id` | issue from this sub-CA |
| `renew_before` | `30d` (default), or a duration such as `720h` |
| `revoke_on_destroy` | `true` (default) |

Exported: `id`, `serial_number`, `certificate_pem`, `chain_pem`, `private_key_pem`,
`not_before`, `not_after`, `status`.

**`qryptex_certificate_profile`**
- Arguments: `name` (changing it makes a new profile), `key_usages`, `ext_key_usages`,
  `validity_days`, `public`, `group`.
- Import: `terraform import qryptex_certificate_profile.web <id>`.

## Data sources

- `qryptex_profile`: a profile by `name`.
- `qryptex_certificate_authorities`: the organization's CAs (`items`: id, tier, parent_id,
  subject_dn, cert_pem, not_after).
- `qryptex_ca_chain`: a CA's chain (`ca_id` → `chain_pem`), for trust stores.

## Development

```bash
make test                                    # unit tests
TF_ACC=1 QRYPTEX_URL=… QRYPTEX_API_KEY=… make testacc
```

`testacc` drives the real Terraform CLI against a PKI. It issues a certificate, checks
that a second plan is empty, renews inside the window, then destroys and checks that the
certificate is revoked. Use a throwaway PKI, never production.

## Releasing

```bash
make release VERSION=0.1.0        # builds 6 platforms and signs SHA256SUMS into dist/
gh release create v0.1.0 dist/* --title v0.1.0 --notes "…"
```

The Terraform Registry picks up the GitHub release. Registry docs are in `docs/`.

Licence: Apache-2.0
