---
page_title: "qryptex_certificate_profile Resource - qryptex"
description: |-
  Manages a certificate profile.
---

# qryptex_certificate_profile (Resource)

## Example

```terraform
resource "qryptex_certificate_profile" "web" {
  name           = "Web servers"
  key_usages     = ["digitalSignature", "keyEncipherment"]
  ext_key_usages = ["serverAuth"]
  validity_days  = 90
}
```

## Schema

- `name` (String, Required) Changing it makes a new profile.
- `validity_days` (Number, Required)
- `key_usages` (List of String) For example `digitalSignature`, `keyEncipherment`.
- `ext_key_usages` (List of String) For example `serverAuth`, `clientAuth`.
- `public` (Boolean) Usable by every department. Default `false`.
- `group` (String) The department that may use it.
- `id` (String, Read-only)

## Import

```shell
terraform import qryptex_certificate_profile.web <id>
```
