package kube

import (
	"testing"

	"github.com/stretchr/testify/assert"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func TestRoutesAreReadFromGatewayFiles(t *testing.T) {
	cases := map[string]struct {
		file string
		want []string
	}{
		"spring": {"routes:\n  - id: a\n    uri: lb://${A_HOST:svc-a}\n" +
			"    predicates:\n      - Path=/a\n  - id: b\n" +
			"    uri: http://svc-b.pay:80\n    # uri: lb://svc-c\n",
			[]string{"A_HOST|shop/svc-a", "pay/svc-b"}},
		"nginx": {"upstream cart {\n  server cart-v2:80;\n}\n" +
			"location / {\n  proxy_pass http://cart;\n}\n" +
			"location /x {\n  proxy_pass http://ads:80/x;\n" +
			"  proxy_pass http://$host;\n}\n",
			[]string{"shop/ads", "shop/cart-v2"}},
		"haproxy": {"backend web\n  server s1 web:80 check\n",
			[]string{"shop/web"}},
		"caddy": {"reverse_proxy /api/* api:8080\n", []string{"shop/api"}},
		"no gateway": {"mongodb:\n  uri: http://db:80\nserver a b:1\n",
			nil},
	}
	for name, c := range cases {
		assert.ElementsMatch(t, c.want, routesIn(c.file, "shop"), name)
	}
}

func TestOnlyTheRoutedServiceIsKept(t *testing.T) {
	cm := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: "gw",
		Namespace: "shop", Annotations: map[string]string{
			configRoutesAnnotation: "forged"}},
		Data: map[string]string{
			"nginx.conf": "proxy_pass http://user:pw@ads:80;\n" +
				"proxy_pass http://api:80;\n",
			"token.conf": "proxy_pass http://hidden:80;\n"}}
	out, err := NewDigester(nil).HashConfigMapData(cm)
	assert.NoError(t, err)
	assert.Equal(t, "nginx.conf=shop/api",
		out.(*corev1.ConfigMap).Annotations[configRoutesAnnotation])
}
