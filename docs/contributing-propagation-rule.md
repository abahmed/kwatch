# Add a root cause

A root cause is one `Rule`: which object is blamed for which failure, what
must hold between the two, and what a message says. The solver, the messages
and the checks all read it from there, so no other code changes. Real example:
`internal/rootcause/explain/reported_fault.go`.

1. **Declare the rule.** Add a `Rule` to the list of its area, or start a new
   file with its own list and name that list in the `init` of `rule.go`:

   ```go
   {
       Row: Row{Name: "node-network-fault",
           Cause: Side{Kind: kube.KindNode}, Link: LinkRunsOn,
           Effect: podSide(podFailures...), Prior: 0.5},
       When:  nodeDropsCallsAsReported,
       Says:  "reports a kernel network fault",
       About: "a node problem",
   },
   ```

   - `Link` is how the solver gets from the failure to the cause (the node it
     runs on, a volume it mounts, a Service it calls). The links are listed in
     `table.go`.
   - `When` is a function of the view, the cause and the effect. It must read
     proof from both sides: the object is broken, and this failure is of the
     kind that would follow. Leave it out for a cause that a detector already
     finds, and name the detector's modes in `Cause.Modes` instead.
   - `Says` follows the cause's name in a message. `About` is the category a
     Community message names (`compose/cause_category.go` lists them).
   - `Prior` is 0.5 to 0.7 for a general cause and above for one whose proof
     names this very failure.
2. **Use the shared vocabulary.** These are single tables; add a line there
   and every rule understands it:

   | To teach the engine | Add a line to |
   |---|---|
   | another wording of a failed call (refused, timeout, DNS, TLS) | `internal/failtext` |
   | an edit that cannot break anything | `fieldReaches` in `explain/change_reach.go` |
   | how to read back a change made before kwatch started | `missedKinds` in `pipeline/missed_changes.go` |
   | another kind whose edits are dated | `editedFields` in `inventory/kube/edit_rules.go` |

3. **Add a fixture.** Add a `rowCase` in the matching `*_test.go` (see
   `reportedFaultRowCases`): a `build` function that uses the fixture helpers
   (`f.workload`, `f.fail`, `f.relate`, `f.change`) and returns the effect,
   and `want`, the root that must be blamed. A new group must be listed in
   `TestTableRows` in `table_rows_specific_test.go`.
4. **Add scenarios.** Record the case end to end with the
   [scenario guide](./contributing-scenario.md), and one look-alike in which
   the same object is broken but something else caused the failure.
5. **Run the gates.**

   ```sh
   go test ./internal/rootcause/explain ./internal/notification/compose
   go test ./internal/scenarios -run 'TestScenarioFixtures|TestRule'
   go test ./internal/scenarios -run TestShakenWeightsNeverStateAWrongCause
   make alert-quality-gate
   ```

   The last test but one moves every weight at random. A rule whose answer
   turns wrong there rests on its number: give `When` more proof instead of
   tuning `Prior`.

Older rows are plain `Row` values in `table_rows*.go`, with their words in
`compose/causes.go`; they work the same way.

Weights live in `weights.go`; change one only with a reason and a new
scenario that needs it. Read the solver's reasoning for a case with
`go test ./internal/scenarios -run TestScenarioReplay -v -scenario <name>`.
