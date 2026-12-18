---
page_title: "qryptex_profile Data Source - qryptex"
description: |-
  Looks up a certificate profile by name.
---

# qryptex_profile (Data Source)

```terraform
data "qryptex_profile" "web" {
  name = "TLS Server"
}
```

- `name` (String, Required)
- `id`, `key_usages`, `ext_key_usages`, `validity_days` (Read-only)
