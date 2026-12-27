package app

import (
	"bytes"
	"context"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/kubernetes/fake"

	"github.com/abahmed/kwatch/internal/config"
	"github.com/abahmed/kwatch/internal/license"
)

func runCheck(t *testing.T, cli licenseCLI) (int, string, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code := cli.check(context.Background(), &out, &errOut)
	return code, out.String(), errOut.String()
}

// The exit codes and the result line are the contract with the chart's
// check Job and the installer.
func TestLicenseCheckCLIAnswers(t *testing.T) {
	w := newLicenseWorld(t)
	key := w.key(license.PlanPro, 30*24*time.Hour)
	cases := map[string]struct {
		key, reject string
		plain       bool
		noCluster   bool
		code        int
		out, text   string
	}{
		"ok": {key: key, code: 0, out: "result=ok\n",
			text: "may run on this cluster"},
		"refused": {key: key, reject: "key_replaced", code: 1,
			out:  "result=refused verdict=key_replaced\n",
			text: "its license key was replaced. Run the installer"},
		"registered to another account": {key: key,
			reject: "cluster_registered_elsewhere", code: 1,
			out:  "result=refused verdict=cluster_registered_elsewhere\n",
			text: "registered to another account. Ask them"},
		"refusal without a signature": {key: key, reject: "revoked",
			plain: true, code: 3, out: "result=no_answer\n",
			text: "Allow port 443"},
		"no key": {code: 4, out: "result=bad_key\n",
			text: "no license key"},
		"not a key": {key: "KW1-secretish", code: 4,
			out: "result=bad_key\n", text: "Copy it again"},
		"no cluster": {key: key, noCluster: true, code: 5,
			out: "result=no_cluster_id\n", text: "kube-system"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			w.refuse(tc.reject)
			w.plainRefusal = tc.plain
			var kube kubernetes.Interface = fake.NewSimpleClientset(
				kubeSystemNS())
			if tc.noCluster {
				kube = fake.NewSimpleClientset()
			}
			code, out, errOut := runCheck(t, testCLI(w, tc.key, kube))
			require.Equal(t, tc.code, code)
			require.Equal(t, tc.out, out)
			require.Contains(t, errOut, tc.text)
			if tc.key != "" {
				require.NotContains(t, out+errOut, tc.key)
			}
		})
	}
	require.Zero(t, w.count("/license/activate"), "a check binds nothing")
}

func TestLicenseCheckCLIWithoutAConnectionIsNoAnswer(t *testing.T) {
	w := newLicenseWorld(t)
	cli := testCLI(w, w.key(license.PlanPro, time.Hour),
		fake.NewSimpleClientset(kubeSystemNS()))
	w.srv.Close()

	code, out, _ := runCheck(t, cli)

	require.Equal(t, checkNoAnswer, code)
	require.Equal(t, "result=no_answer\n", out)
}

// A key past its date still asks: the server may have extended it.
func TestLicenseCheckCLIAsksForAnOldKey(t *testing.T) {
	w := newLicenseWorld(t)
	cli := testCLI(w, w.key(license.PlanPro, time.Hour),
		fake.NewSimpleClientset(kubeSystemNS()))
	w.clock.Advance(2 * time.Hour)

	code, _, _ := runCheck(t, cli)

	require.Equal(t, checkOK, code)
	require.Equal(t, 1, w.count("/license/check"))
}

func TestLicenseCheckReadsTheKeyFileFirst(t *testing.T) {
	path := filepath.Join(t.TempDir(), "license-key")
	require.NoError(t, os.WriteFile(path, []byte("KW1-file\n"), 0o600))
	t.Setenv(checkKeyEnv, " KW1-env ")
	t.Setenv(checkEndpointEnv, "https://license.example.com")

	cfg, err := checkConfig()
	require.NoError(t, err)
	require.Equal(t, "KW1-env", cfg.License.Key)
	require.Equal(t, "https://license.example.com", cfg.License.Endpoint)

	t.Setenv(checkKeyFileEnv, path)
	cfg, err = checkConfig()
	require.NoError(t, err)
	require.Equal(t, "KW1-file", cfg.License.Key)

	t.Setenv(checkKeyFileEnv, path+".gone")
	_, err = checkConfig()
	require.Error(t, err)
}

// The check goes through the proxy of its environment.
func TestLicenseCheckUsesTheEnvironmentsProxy(t *testing.T) {
	cfg, err := checkConfig()
	require.NoError(t, err)
	client, err := defaultLicenseCLI().httpClient(
		config.RuntimeConfigFor(cfg))
	require.NoError(t, err)
	require.NotNil(t, client.Transport.(*http.Transport).Proxy)
}
