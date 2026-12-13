// Package logclass names the cause one container log line states.
//
// It is a small hashed n-gram classifier in pure Go: the weights are
// embedded in the binary (model.bin), nothing runs outside the process
// and nothing leaves the cluster. Classify only answers for a line it is
// sure of, and every doubt is "no class": a stack frame, an info or
// debug line, a line too thin to say anything and a score under the
// class threshold all return false. The caller decides what a class
// means; this package never names a cause by itself.
//
// The feature code mirrors tools/logmodel/train.py exactly. The parity
// test (testdata/parity.jsonl) holds the two together.
package logclass

// Class is the kind of cause a line states.
type Class string

// The classes of the model, as the trainer names them. Unknown is the
// answer for a line that states no cause.
const (
	Connection          Class = "connection"
	InvalidSetting      Class = "invalid-setting"
	RejectedCredentials Class = "rejected-credentials"
	MissingSchema       Class = "missing-schema"
	FullDisk            Class = "full-disk"
	Forbidden           Class = "forbidden"
	Certificate         Class = "certificate"
	PortInUse           Class = "port-in-use"
	ProgramDefect       Class = "program-defect"
	Unknown             Class = "unknown"
)
