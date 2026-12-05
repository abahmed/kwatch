package explain

import (
	"testing"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

func TestScoreErrorClassDictionary(t *testing.T) {
	const (
		fit  = ErrorClassWeight
		miss = -ErrorClassPenalty
	)
	for _, tc := range []struct {
		name  string
		kind  inventory.Kind
		field string
		text  string
		want  float64
	}{
		{"postgres password fits a secret", kube.KindSecret,
			"data.DB_PASSWORD", "FATAL: password authentication failed " +
				"for user \"app\"", fit},
		{"mysql denial fits a secret", kube.KindSecret,
			"data.DB_PASSWORD", "Error 1045 (28000): Access denied for " +
				"user 'app'@'10.0.0.7' (using password: YES)", fit},
		{"redis noauth fits a secret", kube.KindSecret,
			"data.REDIS_PASSWORD", "NOAUTH Authentication required.", fit},
		{"redis wrongpass fits a secret", kube.KindSecret,
			"data.REDIS_PASSWORD", "WRONGPASS invalid username-password " +
				"pair or user is disabled.", fit},
		{"ldap credentials fit a config", kube.KindConfigMap,
			"data.mode", "ldap: Invalid Credentials", fit},
		{"kafka sasl fits a secret", kube.KindSecret, "data.KAFKA_PASS",
			"SASL authentication failed: Invalid username or password",
			fit},
		{"rejected password is no policy's", kube.KindNetworkPolicy, "",
			"FATAL: password authentication failed for user \"app\"",
			miss},
		{"missing relation fits a new image", kube.KindDeployment,
			"spec.template.spec.containers[0].image",
			"ERROR: relation \"orders\" does not exist", fit},
		{"missing mysql table fits a config", kube.KindConfigMap,
			"data.DB_NAME", "Table 'shop.orders' doesn't exist", fit},
		{"unknown column fits a new image", kube.KindDeployment,
			"spec.template.spec.containers[0].image",
			"Error 1054: Unknown column 'status' in 'field list'", fit},
		{"sqlite table fits a new image", kube.KindStatefulSet,
			"spec.template.spec.containers[0].image",
			"sqlite3.OperationalError: no such table: jobs", fit},
		{"missing table is no policy's", kube.KindNetworkPolicy, "",
			"ERROR: relation \"orders\" does not exist", miss},
		{"full disk fits a claim", kube.KindPVC, "spec.resources",
			"write /data/wal: no space left on device", fit},
		{"read only disk fits a volume", kube.KindPV, "spec",
			"open /data/x: read-only file system", fit},
		{"postgres extend fits a node", kube.KindNode, "spec",
			"ERROR: could not extend file \"base/1/2\": No space " +
				"left on device", fit},
		{"full disk is no config's", kube.KindConfigMap, "data.mode",
			"write /data/wal: no space left on device", miss},
		{"forbidden fits a role", "role", "rules",
			"pods is forbidden: User \"system:serviceaccount:shop:api\" " +
				"cannot list resource \"pods\" in API group \"\"", fit},
		{"forbidden is no node's", kube.KindNode, "spec",
			"secrets is forbidden: User \"system:serviceaccount:a:b\" " +
				"cannot get resource \"secrets\"", miss},
		{"expired certificate fits a secret", kube.KindSecret,
			"data.tls.crt", "x509: certificate has expired or is not " +
				"yet valid", fit},
		{"expired certificate is no image's", kube.KindDeployment,
			"spec.template.spec.containers[0].image",
			"tls: failed to verify certificate: x509: certificate has " +
				"expired or is not yet valid", miss},
		{"java trust path fits a config", kube.KindConfigMap,
			"data.ca.pem", "javax.net.ssl.SSLHandshakeException: PKIX " +
				"path building failed", fit},
		{"hostname mismatch fits a secret", kube.KindSecret,
			"data.tls.crt", "x509: certificate is valid for a.local, " +
				"not db.prod", fit},
		{"too many connections fits a policy", kube.KindNetworkPolicy,
			"", "Error 1040: Too many connections", fit},
		{"redis loading fits a policy", kube.KindNetworkPolicy, "",
			"LOADING Redis is loading the dataset in memory", fit},
		{"grpc unavailable fits a policy", kube.KindNetworkPolicy, "",
			"rpc error: code = Unavailable desc = connection error",
			fit},
		{"startup message fits a policy", kube.KindNetworkPolicy, "",
			"FATAL: the database system is starting up", fit},
		{"node json fits a config", kube.KindConfigMap, "data.a.json",
			"SyntaxError: Unexpected token } in JSON at position 41", fit},
		{"python json fits a config", kube.KindConfigMap, "data.a.json",
			"json.decoder.JSONDecodeError: Expecting value: line 1 " +
				"column 1 (char 0)", fit},
		{"python yaml fits a config", kube.KindConfigMap, "data.a.yaml",
			"yaml.scanner.ScannerError: mapping values are not allowed " +
				"here", fit},
		{"java number fits a config", kube.KindConfigMap, "data.PORT",
			"java.lang.NumberFormatException: For input string: \"80a\"",
			fit},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := dictionaryOutcome(t, tc.kind, tc.text)

			requireWeight(t, got, tc.want)
		})
	}
}

// dictionaryOutcome is what the first class that names text says about
// an object of the kind, the step scoreErrorClass takes once the
// failures agree on the class.
func dictionaryOutcome(
	t *testing.T, kind inventory.Kind, text string,
) outcome {
	t.Helper()
	v := newView(newFixture(t).snapshot())
	c := &candidate{id: inventory.CoreID(kind, "shop", "obj")}
	for _, class := range errorClasses {
		if hasMarker(text, class.markers) {
			return v.classOutcome(class, c)
		}
	}
	t.Fatalf("no class names %q", text)
	return outcome{}
}

func TestErrorKindNamesTheError(t *testing.T) {
	for _, tc := range []struct{ text, want string }{
		{"FATAL: password authentication failed for user \"a\"",
			"rejected credentials"},
		{"ERROR: relation \"orders\" does not exist",
			"a missing database table or column"},
		{"write: no space left on device",
			"no disk space or a read-only filesystem"},
		{"pq: column \"total\" does not exist",
			"a missing database table or column"},
		{"x509: certificate has expired or is not yet valid",
			"an expired certificate"},
	} {
		got, ok := ErrorKind(tc.text)
		if !ok || got != tc.want {
			t.Errorf("ErrorKind(%q) = %q, %v; want %q", tc.text, got, ok,
				tc.want)
		}
	}
	for _, text := range []string{"fatal: cannot start",
		"dial tcp 10.0.0.4:5432: connection refused",
		"panic: runtime error: index out of range",
		"ERROR: relation \"orders\" already exists",
		"relation \"orders\" ok\nuser does not exist"} {
		if kind, ok := ErrorKind(text); ok {
			t.Errorf("%q named %q", text, kind)
		}
	}
}
