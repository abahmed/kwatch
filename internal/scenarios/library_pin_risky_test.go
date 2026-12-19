package scenarios

// pinRiskyScenarios pin a rule pair the shadowing report marks risky
// that no earlier scenario can hold: a new image against the Secret it
// reads.
func pinRiskyScenarios() []scenario {
	return []scenario{pinImageNilPointerSecretRotation()}
}

// pinImageNilPointerSecretRotation: a new image and a rotation of a
// Secret the Deployment reads arrive together; the pods panic with a nil
// pointer in code that only the new image has. The rotated token is
// not what the code stops on, so the rollout is the root and the Secret
// is not.
func pinImageNilPointerSecretRotation() scenario {
	return scenario{
		expect: expectation{
			Name: "coupled-image-nil-pointer-secret-rotation",
			Description: "A new image and a rotated Secret arrive " +
				"together and the pods crash with a nil pointer in " +
				"new code.",
			Root: "deployment/billing/audit", Tier: "notify",
			MaxMessages: 2,
			MustNotBlame: []string{"node//n1", "node//n2",
				"secret/billing/audit-secret"},
		},
		build: func(c *cluster) {
			coupledChange(c, coupling{namespace: "billing",
				name: "audit", key: "token", after: "rotated",
				image: "2", secret: true},
				"panic: runtime error: invalid memory address or nil "+
					"pointer dereference at audit/writer.go:88")
		},
	}
}
