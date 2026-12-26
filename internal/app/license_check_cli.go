package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/abahmed/kwatch/internal/config"
	"github.com/abahmed/kwatch/internal/license"
)

// Exit codes of `kwatch license check`. The chart's check Job and the
// installer act on them, so a number never changes its meaning. A wrong
// use of the command exits with 2, like every other command.
const (
	checkOK = 0
	// checkRefused: the server answered with a refusal it signed for
	// this license, cluster and request.
	checkRefused = 1
	// checkNoAnswer: no connection, a timeout, a rate limit, a server
	// error, or a refusal that is not signed. It says nothing about the
	// license.
	checkNoAnswer = 3
	// checkBadKey: no key, or one kwatch did not issue.
	checkBadKey = 4
	// checkNoClusterID: the kube-system namespace cannot be read.
	checkNoClusterID = 5
)

// The environment of `kwatch license check`. The key is never taken from
// an argument, where any process on the node could read it.
const (
	checkKeyEnv      = "KWATCH_LICENSE_KEY"
	checkKeyFileEnv  = "KWATCH_LICENSE_KEY_FILE" // wins over checkKeyEnv
	checkEndpointEnv = "KWATCH_LICENSE_ENDPOINT"
)

// maxKeyFileBytes caps what is read from the key file.
const maxKeyFileBytes = 64 << 10

// LicenseCheck implements `kwatch license check`: it asks the license
// server whether the key may run on this cluster, and changes nothing
// anywhere. The last line of out is the result for scripts
// (result=ok|refused verdict=<v>|no_answer|bad_key|no_cluster_id);
// errOut has the sentence for people. It reads no configuration file, so
// it also runs where none is mounted.
func LicenseCheck(out, errOut io.Writer) int {
	ctx, cancel := context.WithTimeout(
		context.Background(), licenseCLITimeout)
	defer cancel()
	cli := defaultLicenseCLI()
	cli.loadConfig = checkConfig
	return cli.check(ctx, out, errOut)
}

// checkConfig is the configuration of a check: the defaults, and the key
// and endpoint of the environment.
func checkConfig() (*config.Config, error) {
	cfg := config.DefaultConfig()
	cfg.License = config.License{
		Key: os.Getenv(checkKeyEnv), Endpoint: os.Getenv(checkEndpointEnv),
	}
	if path := os.Getenv(checkKeyFileEnv); path != "" {
		key, err := readKeyFile(path)
		if err != nil {
			return nil, err
		}
		cfg.License.Key = key
	}
	cfg.License.Key = strings.TrimSpace(cfg.License.Key)
	return cfg, nil
}

func readKeyFile(path string) (string, error) {
	f, err := os.Open(path) // #nosec G304 -- the operator names the file
	if err != nil {
		return "", fmt.Errorf("read the license key file: %w", err)
	}
	defer func() { _ = f.Close() }()
	raw, err := io.ReadAll(io.LimitReader(f, maxKeyFileBytes))
	if err != nil {
		return "", fmt.Errorf("read the license key file: %w", err)
	}
	return string(raw), nil
}

func (c licenseCLI) check(ctx context.Context, out, errOut io.Writer) int {
	answer := c.checkAnswer(ctx)
	_, _ = fmt.Fprintln(errOut, answer.text)
	_, _ = fmt.Fprintln(out, "result="+answer.result)
	return answer.code
}

// checkResult is one answer of `kwatch license check`. No field ever
// holds the key.
type checkResult struct {
	code   int
	result string
	text   string
}

func (c licenseCLI) checkAnswer(ctx context.Context) checkResult {
	cfg, err := c.loadConfig()
	if err != nil {
		return checkResult{checkBadKey, "bad_key", "ERROR: " + err.Error()}
	}
	key, bad := c.checkKey(cfg.License.Key)
	if bad != nil {
		return *bad
	}
	kube, err := c.kube()
	if err != nil {
		return noClusterID(err)
	}
	uid, err := kubeSystemUID(kube)(ctx)
	if err != nil {
		return noClusterID(err)
	}
	return c.askServer(ctx, cfg, key, clusterIDFromUID(uid))
}

func (c licenseCLI) verifierOrDefault() *license.Verifier {
	if c.verifier != nil {
		return c.verifier
	}
	return license.DefaultVerifier()
}

// checkKey accepts a key kwatch issued. Whether an old one is still good
// is the server's answer.
func (c licenseCLI) checkKey(raw string) (license.Key, *checkResult) {
	if raw == "" {
		return license.Key{}, &checkResult{checkBadKey, "bad_key",
			"ERROR: there is no license key in " + checkKeyFileEnv +
				" or " + checkKeyEnv + "."}
	}
	_, err := c.verifierOrDefault().VerifyKey(raw, c.now())
	if err == nil || errors.Is(err, license.ErrExpired) {
		var key license.Key
		if key, err = license.ParseKey(raw); err == nil {
			return key, nil
		}
	}
	return license.Key{}, &checkResult{checkBadKey, "bad_key",
		"ERROR: this is not a kwatch license key. Copy it again."}
}

func noClusterID(err error) checkResult {
	return checkResult{checkNoClusterID, "no_cluster_id",
		"ERROR: cannot read the kube-system namespace, which names " +
			"this cluster: " + err.Error()}
}

// askServer sends the question. Only a refusal the server signed for
// exactly this question is a refusal.
func (c licenseCLI) askServer(
	ctx context.Context, cfg *config.Config, key license.Key,
	cluster string,
) checkResult {
	httpClient, err := c.httpClient(config.RuntimeConfigFor(cfg))
	if err != nil {
		return noAnswer(err)
	}
	client := &license.Client{Endpoint: cfg.License.Endpoint,
		HTTP: httpClient, UserAgent: "kwatch-license/1"}
	res, err := client.Check(ctx, cfg.License.Key, cluster)
	if err == nil {
		return checkResult{checkOK, "ok",
			"This license may run on this cluster."}
	}
	verdict, refusedErr := c.verifierOrDefault().VerifyRefusal(
		res.Refusal, key.LID, cluster, res.Nonce)
	if refusedErr != nil {
		return noAnswer(err)
	}
	text := textFor(license.Status{
		State: license.StateRefused, Verdict: verdict})
	return checkResult{checkRefused, "refused verdict=" + string(verdict),
		"ERROR: kwatch cannot watch this cluster: " + text.String()}
}

func noAnswer(err error) checkResult {
	return checkResult{checkNoAnswer, "no_answer",
		"ERROR: no answer from api.kwatch.dev. Allow port 443, or set " +
			"app.proxyURL. (" + err.Error() + ")"}
}
