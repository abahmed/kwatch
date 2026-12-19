package compose

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

func TestServesSentences(t *testing.T) {
	ing := inventory.CoreID(kube.KindIngress, "shop", "web")
	at := func(host string, ready, total int) incident.Reach {
		return incident.Reach{Host: host, Source: ing, Ready: ready,
			Total: total}
	}
	many := []incident.Reach{}
	for _, h := range []string{"a", "b", "c", "d", "e", "f", "g"} {
		many = append(many, at(h+".example.com", 2, 2))
	}
	tests := []struct {
		name  string
		reach []incident.Reach
		want  string
	}{
		{"nothing found", nil, ""},
		{"one address", []incident.Reach{at("api.example.com", 2, 2)},
			"Serves api.example.com via ingress web."},
		{"five are named, the rest counted", many,
			"Serves a.example.com via ingress web, b.example.com via " +
				"ingress web, c.example.com via ingress web, " +
				"d.example.com via ingress web, e.example.com via " +
				"ingress web and 2 more."},
		{"an address with no ready endpoint is told as down instead",
			[]incident.Reach{at("api.example.com", 0, 2)}, ""},
		{"some endpoints gone is told as partial instead",
			[]incident.Reach{at("api.example.com", 1, 2)}, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := servesSentences(caseFacts{reach: tc.reach})
			if tc.want == "" {
				assert.Empty(t, got)
				return
			}
			assert.Len(t, got, 1)
			assert.Equal(t, tc.want, got[0].text)
			assert.Equal(t, partConsequence, got[0].part)
		})
	}
}

// An Ingress already named as unable to serve traffic carries its
// addresses in that sentence: the "Serves … via ingress" line would name
// the Ingress twice.
func TestServedAddressesJoinTheIngressThatCannotServe(t *testing.T) {
	ing := inventory.CoreID(kube.KindIngress, "shop", "web")
	root := inventory.CoreID(kube.KindDeployment, "shop", "cache")
	reach := []incident.Reach{{Host: "api.example.com", Source: ing,
		Ready: 2, Total: 2}}
	tests := []struct {
		name   string
		impact []inventory.EntityID
		serves bool
	}{
		{"the Ingress is named", []inventory.EntityID{ing}, false},
		{"the Ingress is not named", nil, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := caseFacts{reach: reach, p: incident.Incident{
				Root: root, Impact: tc.impact}}

			serves := servesSentences(f)
			impact := impactSentences(f)

			if tc.serves {
				assert.Len(t, serves, 1)
				assert.Empty(t, impact)
				return
			}
			assert.Empty(t, serves)
			assert.Len(t, impact, 1)
			assert.Contains(t, impact[0].text, "can't serve traffic, so "+
				"users of api.example.com are affected.")
		})
	}
}
