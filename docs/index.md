---
page_title: "Provider: Qryptex"
description: |-
  Issue and renew certificates, and manage certificate profiles, in a Qryptex PKI.
---

# Qryptex Provider

Issue and renew certificates, and manage certificate profiles, in a
[Qryptex PKI](https://qryptex.ai). Works with Terraform and OpenTofu.

The provider signs in with an **API key**. An organization admin makes one in the Qryptex
portal under **Administration → API keys**. Give it the certificate permissions, and the
profile permissions if Terraform manages profiles.

## Example

```terraform
terraform {
  required_providers {
    qryptex = { source = "qryptexai/qryptex" }
  }
}

provider "qryptex" {} # QRYPTEX_URL and QRYPTEX_API_KEY from the environment

data "qryptex_profile" "web" {
  name = "TLS Server"
}

resource "qryptex_certificate" "www" {
  profile_id   = data.qryptex_profile.web.id
  common_name  = "www.example.com"
  sans         = ["www.example.com", "example.com"]
  renew_before = "30d"
}
```

## Schema

- `url` (String) Your PKI's address, for example `https://pki.example.com`. Default: the
  `QRYPTEX_URL` environment variable.
- `api_key` (String, Sensitive) The API key. Default: the `QRYPTEX_API_KEY` environment
  variable. Keep it out of `.tf` files.
