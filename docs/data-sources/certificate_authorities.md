---
page_title: "qryptex_certificate_authorities Data Source - qryptex"
description: |-
  Lists the organization's certificate authorities.
---

# qryptex_certificate_authorities (Data Source)

```terraform
data "qryptex_certificate_authorities" "all" {}
```

- `items` (List of Object, Read-only): `id`, `tier`, `parent_id`, `subject_dn`, `cert_pem`,
  `not_after`.
