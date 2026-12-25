package explain

import (
	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

var gatewayRowCases = []rowCase{
	{row: RuleGatewayConfigEdited, want: "ingress/shop/web",
		build: func(f *fixture) inventory.EntityID {
			svc := inventory.CoreID(kube.KindService, "shop", "admin")
			ing := inventory.CoreID(kube.KindIngress, "shop", "web")
			f.add(svc, ing)
			f.relate(ing, inventory.RoutesTo, svc)
			f.change(ing, 1, "spec.rules")
			f.fail(svc, detection.ModeRequestsFailing, failingH, 2, "")
			return svc
		}},
}
