package scenarios

import (
	"time"

	corev1 "k8s.io/api/core/v1"
)

// errorDictionaryScenarios are failures whose application error names
// the kind of cause: rejected credentials points at the Secret that was
// edited, a missing table at the image that expects a migration.
func errorDictionaryScenarios() []scenario {
	return []scenario{
		errdictPasswordRejected(), errdictMissingTable(),
		errdictRedisNoauth(), errdictCertificateExpired(),
		errdictDiskFull(), errdictNoCauseNamed(),
	}
}

func errdictSecretScenario(
	name, description, ns, app, key, trace string,
) scenario {
	return scenario{
		expect: expectation{
			Name: name, Description: description,
			Root: "secret/" + ns + "/" + app + "-secret",
			Tier: "notify", MaxMessages: 2,
			MustNotBlame: []string{"node//n1", "node//n2"},
		},
		build: func(c *cluster) {
			coupledChange(c, coupling{namespace: ns, name: app,
				key: key, after: "rotated", image: "4", secret: true},
				trace)
		},
	}
}

// errdictPasswordRejected: a new image and an edited database Secret
// land together; PostgreSQL refuses the password.
func errdictPasswordRejected() scenario {
	return errdictSecretScenario("errdict-password-rejected-secret",
		"A new image and an edited database Secret arrive together and "+
			"the pods fail with a rejected PostgreSQL password.",
		"shop", "orders", "DB_PASSWORD",
		"FATAL: password authentication failed for user \"orders\"")
}

// errdictRedisNoauth: the same pair, for a Redis password.
func errdictRedisNoauth() scenario {
	return errdictSecretScenario("errdict-redis-noauth",
		"A new image and an edited Redis Secret arrive together and "+
			"the pods fail with NOAUTH from Redis.",
		"shop", "sessions", "REDIS_PASSWORD",
		"redis: NOAUTH Authentication required.")
}

// errdictCertificateExpired: the TLS Secret was replaced with a
// certificate that has ended; the pods say so.
func errdictCertificateExpired() scenario {
	return errdictSecretScenario("errdict-certificate-expired-secret",
		"A new image and an edited TLS Secret arrive together and the "+
			"pods fail with an expired certificate.",
		"shop", "gateway", "tls.crt",
		"tls: failed to verify certificate: x509: certificate has "+
			"expired or is not yet valid")
}

// errdictMissingTable: only the image changes; the new code reads a
// table that no migration has created.
func errdictMissingTable() scenario {
	return scenario{
		expect: expectation{
			Name: "errdict-missing-table-new-image",
			Description: "A new image rolls out and its pods fail " +
				"because a database table does not exist.",
			Root: "deployment/shop/billing", Tier: "notify",
			MaxMessages:  2,
			MustNotBlame: []string{"node//n1", "node//n2"},
		},
		build: func(c *cluster) {
			repo := "registry.example.com/billing:"
			w := c.deployment("shop", "billing", repo+"6.3", 2)
			c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"))
			c.list(w.objects())
			c.list(w.pod(0, "n1"), w.pod(1, "n2"))
			c.after(10 * time.Minute)
			rs := w.rollout(func(spec *corev1.PodSpec) {
				spec.Containers[0].Image = repo + "6.4"
			})
			c.update(w.deployment)
			c.create(rs)
			c.create(w.pod(0, "n1", startedNow, notReady))
			c.after(40 * time.Second)
			trace := "ERROR: relation \"invoices\" does not exist"
			for _, restarts := range []int32{2, 4, 6} {
				for i := range 2 {
					c.update(w.pod(i, "n"+itoa(i+1), startedNow,
						crashLoop(1, "Error", trace, restarts)))
				}
				w.setReady(0)
				c.update(w.objects())
				c.after(90 * time.Second)
			}
		},
	}
}

// errdictDiskFull: a claim fills up and PostgreSQL cannot extend its
// files.
func errdictDiskFull() scenario {
	return scenario{
		expect: expectation{
			Name: "errdict-disk-full-claim",
			Description: "A database's PersistentVolumeClaim fills up " +
				"and PostgreSQL cannot extend its files.",
			Root: "persistentvolumeclaim/data/pgdata",
			Tier: "notify", MaxMessages: 2,
			MustNotBlame: []string{"node//w3",
				"persistentvolume//pv-pgdata-0",
				"storageclass//premium-ssd"},
		},
		build: func(c *cluster) {
			c.list(c.node("w3", "zone-c"))
			claim := storageBoundClaim(c, "data", "pgdata",
				"premium-ssd", "50Gi", "pv-pgdata-0")
			c.list(scheduleClass(c, "premium-ssd", "Immediate"),
				storageVolume(c, claim, "pv-pgdata-0"), claim)
			w := c.deployment("data", "postgres",
				"registry.example.com/postgres:16", 1)
			storageMount(w, claim.Name)
			c.list(w.objects())
			c.list(w.pod(0, "w3"))
			c.after(4 * time.Minute)
			storageCrashLoop(c, w, "w3", "PANIC: could not write to "+
				"file \"pg_wal/xlogtemp.9\": No space left on device", 6)
		},
	}
}

// errdictNoCauseNamed: nothing changed anywhere; the app fails with a
// missing table and the message names the kind of error.
func errdictNoCauseNamed() scenario {
	return scenario{
		expect: expectation{
			Name: "errdict-no-cause-names-the-error",
			Description: "An app crash-loops on two healthy nodes with " +
				"a missing database table and nothing else changed.",
			Root: "deployment/shop/api", Tier: "notify", MaxMessages: 2,
			MustNotBlame: []string{"node//n1", "node//n2", "zone//zone-a"},
		},
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"))
			w := c.deployment("shop", "api", "registry.example.com/api:3.4",
				2)
			c.list(w.objects())
			c.list(w.pod(0, "n1"), w.pod(1, "n2"))
			c.after(time.Minute)
			nodeCrashWorkload(c, w, []string{"n1", "n2"},
				"ERROR: relation \"orders\" does not exist")
		},
	}
}
