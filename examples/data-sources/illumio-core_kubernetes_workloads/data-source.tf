# Every Deployment in the shop namespace that the PCE knows.
data "illumio-core_kubernetes_workloads" "shop" {
  namespace = "shop"
  kind      = "Deployment"
}

output "shop_workloads" {
  value = { for w in data.illumio-core_kubernetes_workloads.shop.items : w.name => w.enforcement_mode }
}
