data "illumio-core_security_principal" "finance" {
  name = "Finance"
}

output "finance_sid" {
  value = data.illumio-core_security_principal.finance.sid
}
