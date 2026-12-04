data "illumio-core_saml_configs" "all" {}

output "acs_urls" {
  value = { for c in data.illumio-core_saml_configs.all.items : c.cluster_fqdn => c.consumer_service_url }
}
