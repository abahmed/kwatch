package investigate

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

func TestServicePathWordsNameThePartThatFails(t *testing.T) {
	service := inventory.CoreID(kube.KindService, "data", "db")
	up := kube.PathPod{Node: "n1", Reached: true}
	silent, refusing := kube.PathPod{Node: "n2"},
		kube.PathPod{Node: "n1", Refused: true}
	for want, r := range map[string]kube.ServicePathResult{
		"kwatch checked: the name db.data does not resolve, while its " +
			"pods accept a connection from kwatch.": {NameMissing: true,
			Pods: []kube.PathPod{up}},
		"kwatch checked: the name db.data gets no answer from DNS, while " +
			"its pods accept a connection from kwatch.": {
			NameUnanswered: true, Reached: true, Pods: []kube.PathPod{up}},
		"kwatch checked: the pods of db.data on n1 accept a connection " +
			"from kwatch, those on n2 do not.": {Reached: true,
			Pods: []kube.PathPod{up, silent}},
		"kwatch checked: the pods of db.data accept a connection from " +
			"kwatch, its Service address 10.96.0.9:5432 does not.": {
			Pods: []kube.PathPod{up}},
		"kwatch checked: the Ready pods of db.data refuse connections " +
			"themselves, so the fault is not on the way to them.": {
			Pods: []kube.PathPod{refusing}},
		"kwatch checked: db.data resolves, and its Service address and " +
			"pods accept a connection from kwatch.": {Reached: true,
			Pods: []kube.PathPod{up}},
		"": {Pods: []kube.PathPod{silent}},
	} {
		r.Service, r.Port, r.Address = service, 5432, "10.96.0.9"
		assert.Equal(t, want, servicePathWords(r))
	}
}

func TestServiceAtReadsANameAsAPodSaysIt(t *testing.T) {
	m := testModel(t)
	assert.False(t, exists(serviceAt(m, "shop", "api.example.com")))
	assert.False(t, exists(serviceAt(m, "shop", "10.9.9.9")))
	assert.False(t, exists(serviceAt(m, "shop", "nothing")))
}

func exists(_ inventory.EntityID, ok bool) bool { return ok }
