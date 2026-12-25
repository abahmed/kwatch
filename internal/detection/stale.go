package detection

import (
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
)

// While a watch keeps failing, the cache holds what was true when it
// broke. A detector reads the same attributes again and again, and only
// the clock moves: a node that was NotReady for a second then is "not
// ready for two minutes" now, though it may have recovered at once. So
// no finding begins and none ends over such an object, whichever
// detector it is; the list that ends the gap says what is true. An
// object an event still reaches is judged as usual.

// staleNoteWindow is how recent an event about an object of a stale
// kind must be for the object to be judged.
const staleNoteWindow = time.Minute

// staleOver reports an entity whose kind's watch does not get through
// and that no event tells about either. It asks for another evaluation:
// a list that finds the object unchanged raises none of its own.
func (r *Registry) staleOver(ctx Context, id inventory.EntityID) bool {
	if r.fresh == nil || r.fresh(id.Kind) ||
		len(ctx.Model.Notes(id, ctx.Now.Add(-staleNoteWindow))) > 0 {
		return false
	}
	ctx.RecheckAfter(incompleteRecheck)
	return true
}
