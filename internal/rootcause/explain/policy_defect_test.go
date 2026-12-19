package explain

import "testing"

// A policy that would cut a configured call is not blamed for a crash
// whose own words are a defect of the program and name no call.
func TestPolicyIsNotBlamedForAProgramDefect(t *testing.T) {
	f := newFixture(t)
	api := policyFixture(f)
	for _, pod := range api {
		f.failError(containerOf(pod), "CrashLoop",
			"panic: runtime error: index out of range [3] with length 3")
	}
	policy := addPolicy(f, "shop", "deny-all", denyEgress)
	f.change(policy, 1)

	if c, ok := f.explain().CauseOf(containerOf(api[0])); ok &&
		c.Root == policy {
		t.Fatalf("blamed a policy for a program defect: %v", c.Root)
	}
}
