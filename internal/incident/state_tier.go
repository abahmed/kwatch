package incident

// State is an incident's lifecycle stage.
type State uint8

// Lifecycle states.
const (
	// Settling incidents collect related findings before the first message.
	Settling State = iota + 1
	// Open incidents have been announced and are still failing.
	Open
	// Recovering incidents have no active findings and wait for the hold.
	Recovering
	// Flapping incidents keep failing and recovering; transitions are
	// silent until the pattern changes or it becomes stable.
	Flapping
	// Resolved incidents are closed.
	Resolved
)

// Tier is how loudly an incident is delivered.
type Tier uint8

// Tiers from quietest to loudest.
const (
	Silent Tier = iota
	Digest
	Notify
	Page
)
