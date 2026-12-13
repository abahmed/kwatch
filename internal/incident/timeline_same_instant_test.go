package incident

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// One revision that moves several members writes its line once: the
// same words about the same thing at the same instant are one event.
// Other entities, other words and later instants still count.
func TestTimelineKeepsOneEventPerInstant(t *testing.T) {
	p := &Incident{}
	a := entity(kube.KindPod, "api-1")
	b := entity(kube.KindPod, "api-2")

	for range 6 {
		p.note(at(0), "cause revised: now explained by service shop/db")
	}
	p.noteAbout(at(0), "joined", &a)
	p.noteAbout(at(0), "joined", &a)
	p.noteAbout(at(0), "joined", &b)
	p.note(at(time.Second), "cause revised: now explained by service shop/db")

	assert.Len(t, p.Timeline, 4)
}
