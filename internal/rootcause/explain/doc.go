// Package explain is the root-cause engine: a propagation table, a
// candidate walk, scorers and a greedy weighted set-cover solver. The
// incident manager solves through a Solver, which caches areas and
// solves again only those a change can affect.
//
// In: a Snapshot of the inventory and its active findings. Out: an
// Explanation that groups the failing entities into connected areas and
// names causes that cover each area, chosen greedily by score, with a
// confidence, the alternatives and a reasoning trace.
//
// The steps are small and each lives in its own file:
//
//   - table.go lists how failure spreads, as plain data; the rows
//     live in table_rows*.go by area (control plane, access, traffic,
//     node lifecycle, operators, containers), next to the read-time
//     hops (virtual*.go) that reach their causes.
//   - self.go and self_config.go say why a workload is its own cause:
//     its own edit, its limits, its probes.
//   - walk.go walks upstream from every failing entity to find
//     candidates.
//   - scorer_*.go add or subtract evidence, one Contribution per
//     scorer with a rootcause.ProofCode and its numbers; weights.go
//     holds every weight with the reason for its value.
//   - solver.go picks the causes with a greedy weighted set cover.
//   - incremental.go caches areas between solves.
//   - adapter.go and history.go read the inventory: links, changes,
//     change-set outcomes and baselines; Record turns a Cause into the
//     rootcause.CauseRecord an incident keeps.
//
// Evidence that is not a finding (what a probe saw of an endpoint, what
// a metrics backend measured, what a node's events say) is written into
// the inventory by its source; the engine reads it back and never
// queries a source. A source enters at the layer it belongs to, and a
// new one picks the layer rather than adding a pattern:
//
//   - It changes which pseudo modes a hop has: register an
//     evidenceSource from init() (evidence_source.go) for the entity
//     kind and link, and read the entity's attributes or notes in it.
//     Probes (virtual_probe_degraded.go) and metrics
//     (virtual_backend_saturated.go) do. Sources of one kind and link
//     must not overlap; the first to answer wins.
//   - It moves a score: append a scorer to scorers from init()
//     (scorer_metrics.go). It may also read the notes of a source.
//   - It is a finding about an entity: it is not explain's. Add a
//     function to that entity's Detect in internal/detection/detectors
//     (nodeSignalFindings for node health), and an existing row matches
//     its mode.
//
// A source with a row of its own adds the row to its own table file and
// its name to rule_names.go; it adds nothing else to the shared reads.
//
// Rows match finding modes by the detection.Mode constants; the modes
// explain reads itself for candidates without a finding (a change, an
// absence, a failed call) are its pseudo modes. A Cause's Summary and a
// Contribution's Text are for traces: writers read Row, Mode and Code.
//
// Explain is a pure function: it does no I/O and reads no clock.
package explain
