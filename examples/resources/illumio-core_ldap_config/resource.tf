resource "illumio-core_ldap_config" "corp" {
  name                         = "corp AD"
  address                      = "ldap.my-company.com"
  port                         = 636
  authentication_method        = "LDAPS"
  bind_distinguished_name      = "cn=illumio,ou=service,dc=my-company,dc=com"
  bind_password                = var.ldap_bind_password
  user_base_distinguished_name = "ou=people,dc=my-company,dc=com"
  username_attribute           = "sAMAccountName"
  full_name_attribute          = "displayName"
  user_memberof_attribute      = "memberOf"
}

variable "ldap_bind_password" {
  type      = string
  sensitive = true
}
