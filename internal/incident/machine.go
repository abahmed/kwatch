package incident

import (
	"github.com/abahmed/kwatch/internal/inventory"
)

// EarlierMachine reports a change of a node made before the node there
// now was created (earlierMachine): a machine that had the same name
// before it, whose change broke nothing on the machine there now. The
// investigation reads it so its change facts skip what the messages
// already skip.
func EarlierMachine(model inventory.Reader, change inventory.Change) bool {
	return earlierMachine(model, change)
}
