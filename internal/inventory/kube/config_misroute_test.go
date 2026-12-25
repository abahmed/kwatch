package kube

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func springRoutes(routes ...string) string {
	var b strings.Builder
	b.WriteString("routes:\n")
	for _, r := range routes {
		id, uri, _ := strings.Cut(r, "=")
		b.WriteString("  - id: " + id + "\n    uri: lb://" + uri +
			"\n    predicates:\n      - Path=/" + id + "/**\n")
	}
	return b.String()
}

func nginxRoutes(routes ...string) string {
	var b strings.Builder
	for _, r := range routes {
		path, host, _ := strings.Cut(r, "=")
		b.WriteString("location /api/" + path + "/ {\n  proxy_pass http://" +
			host + ":80;\n}\n")
	}
	return b.String()
}

func TestCrossedRoutesAreTheOnesThatBreakTheFilesNaming(t *testing.T) {
	kept := []string{"cart=ts-cart-svc", "user=ts-user-svc",
		"seat=ts-seat-svc", "food=${FOOD_HOST:ts-food-svc}"}
	with := func(more ...string) []string {
		return append(append([]string(nil), kept...), more...)
	}
	for name, c := range map[string]struct {
		text string
		want []string
	}{
		"all kept": {springRoutes(with("order=ts-order-svc")...), nil},
		"another route's Service": {
			springRoutes(with("order=${FOOD_HOST:ts-food-svc}")...),
			[]string{"f=order|FOOD_HOST|shop/ts-food-svc|" +
				"shop/ts-order-svc|shared"}},
		"a Service of no route": {
			springRoutes(with("order=orders-v2")...),
			[]string{"f=order||shop/orders-v2|shop/ts-order-svc|"}},
		"its own Service has another route": {springRoutes(with(
			"order=ts-order-svc", "order-old=ts-order-svc")...),
			[]string{"f=order-old||shop/ts-order-svc|" +
				"shop/ts-order-old-svc|shared"}},
		"swapped, so both are reached": {springRoutes(with(
			"a=ts-b-svc", "b=ts-a-svc")...), nil},
		"too few to show a naming": {springRoutes("cart=ts-cart-svc",
			"user=ts-user-svc", "order=ts-cart-svc"), nil},
		"too many break it": {springRoutes(with("x=ts-cart-svc",
			"y=ts-cart-svc")...), nil},
		"nginx": {nginxRoutes("cart=cart", "user=user", "seat=seat",
			"food=food", "order=cart"),
			[]string{"f=order||shop/cart|shop/order|shared"}},
	} {
		cm := &corev1.ConfigMap{
			ObjectMeta: metav1.ObjectMeta{Namespace: "shop"},
			Data:       map[string]string{"f": c.text}}
		assert.Equal(t, c.want, configMapMisroutes(cm), name)
	}
}
