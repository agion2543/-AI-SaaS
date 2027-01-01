package model
import "testing"
func TestZhongcaokaOnly(t *testing.T){
 m:=Merchant{Status:"active",SubscriptionPlan:MerchantZhongcaokaPlanName,SubscriptionStatus:MerchantSubscriptionStatusFree}
 if !m.IsZhongcaokaOnly()||m.IsBasicFree()||m.ProductLine()!="zhongcaoka"{t.Fatal(m)}
}
