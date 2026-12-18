---
page_title: "qryptex_ca_chain Data Source - qryptex"
description: |-
  A CA's certificate chain, for trust stores.
---

# qryptex_ca_chain (Data Source)

```terraform
data "qryptex_ca_chain" "issuing" {
  ca_id = "…"
}
```

- `ca_id` (String, Required)
- `chain_pem` (String, Read-only)
