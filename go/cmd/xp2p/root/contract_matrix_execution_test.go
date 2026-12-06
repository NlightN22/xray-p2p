package root

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

var logTimestampPattern = regexp.MustCompile(`(?m)^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d+)?Z`)
var expiryDaysPattern = regexp.MustCompile(`expires in -?\d+ days`)

var humanBaselineDigests = map[string]string{
	"xp2p client forward list":        "61cc0911cd51e9202099a12879b83ce3d76e8c8d6ce81d3ea514e8041965a41d",
	"xp2p client dns-forward list":    "b9c5213e8c7184e024fd0fabae91122e4667927ded6e39d7860033b5f76d5349",
	"xp2p client dns-forward add":     "8d7e936b0a7ee106cac26f1ec162c97e3e203cc252d9e5626e9b300188ab099a",
	"xp2p client dns-forward remove":  "972e9c90f9d46f0bc412c4cfabac84e90863449b51d781a8cd071639a32e008e",
	"xp2p client group list":          "d2e06c9bf3f108f1720c422146aa999f152c7dc4d300e0eff7e46a0c02d47958",
	"xp2p client list":                "ed3a4389ed1bd63176519c0f6695d5e353fbd67e55a5fac34a5ae9a54d4a0076",
	"xp2p client mode":                "9c27100236b105e08827018e7dbca1cd18dabf4105a48d1a8bb9e44c2f22bba3",
	"xp2p client remove":              "db27edc155aef630152177b0ef04a5afc7191d104d24c741a2babf0ef5b62a05",
	"xp2p client obs":                 "3d076856f2d6a5211d0e11757f8e11efeac60b03484b2712e992345590a2a798",
	"xp2p client redirect list":       "261750e95c7fad8063a4df729267dc84a21986a88fdb78d1af422286ef44f1bf",
	"xp2p client reverse list":        "dba165b80f617f6bb8d68a0ac27399b583fbb6c5a6e09fd74f9456e013dc48df",
	"xp2p client service status":      "a5bb596c66e3a674dd9f8c9a619e3c93943356f4065500354902affe0845059b",
	"xp2p client service restart":     "ec68cdeaaf7554d881e3037caf33d120a42c7b1efa5770cf60d486611c2ab5c6",
	"xp2p client service start":       "9912b15e1a48065c7637d1789c7ba5000895a008107510e4184d8c1810240f34",
	"xp2p client service stop":        "eb54b5c5ce25502bf3bad858189a0ea3b93d3bca50e4d9683b105923724ebf52",
	"xp2p client state":               "4be111afc78814594790bb2a0808cfc947b97ffe055ddcb122e94c1eb316f96f",
	"xp2p client subscription offers": "10d2a8c8ce02c4fa4df94500e3fc4ed0dfc7a6308bb626b8d810dc80fc2266c2",
	"xp2p client subscription status": "b902257fb2a1b3f254de1ddd13f26e3d47507a6d2d8f5025e9c7518250ff7704",
	"xp2p heartbeat contract":         "f40c05e3d46a73d7e1445db6fedc953a65f8ee65af751ee730c4efe1dda81791",
	"xp2p nat-redirect list":          "192df5a2fa7407e711cdbf08955880814baf7a0955da786adaf4ab72006b8db9",
	"xp2p nat-redirect add":           "4379792348e26b4a8d934563c6b42a386a272ee5b766e7a912c628451f1b553c",
	"xp2p nat-redirect remove":        "b126d344d9a5d8247e32a1292f506c8ec69c2f175f379f1de606c17a339b1b08",
	"xp2p server cert state":          "b5a7fa65293ada8b7e53e1aaec5af341e3a5c6cc0d1f57b81cc2a521628b6537",
	"xp2p server cert set":            "5f6d509889f394332271abefecd3ac6893c426e4f537d184b3144aaba96f6015",
	"xp2p server dns-forward list":    "b9c5213e8c7184e024fd0fabae91122e4667927ded6e39d7860033b5f76d5349",
	"xp2p server dns-forward add":     "8d7e936b0a7ee106cac26f1ec162c97e3e203cc252d9e5626e9b300188ab099a",
	"xp2p server dns-forward remove":  "972e9c90f9d46f0bc412c4cfabac84e90863449b51d781a8cd071639a32e008e",
	"xp2p server forward list":        "61cc0911cd51e9202099a12879b83ce3d76e8c8d6ce81d3ea514e8041965a41d",
	"xp2p server ha channel inspect":  "025b214b8a50f135b4bc2206a4e53aceef790d8cc6c64a13741d67472ffe7b7f",
	"xp2p server ha channel list":     "bc512408ba1dc05dd3de6cad9f23d4f106edefc499a71a4176bfc6e08e103b65",
	"xp2p server ha group inspect":    "14ffb7a4d36badd2ed3c192b95c40e58b7c299005b3b718e39200e849b0f60ba",
	"xp2p server ha member list":      "2f3a3a348949e6bfb17c37e62d5a54f6b714e0a95729f84c638d66ef7936ef95",
	"xp2p server ha peer list":        "eea2e8910550cb6ccf0ccdc87f13c95ec51fbe45fbd910fc794fb5512b274e15",
	"xp2p server ha redirect list":    "a1f8d248f6268a7b7b12ffa63b5ee690c6535d1c950b1e30b7a0e203f3f7fa59",
	"xp2p server ha status":           "9ee8388d93fc04cef03292ff9881a81816dc670ea2b9b39050001ec827c542e6",
	"xp2p server identity status":     "aa4534f78a748eab63dadc56a2b9cdbdc82d2305438936a6063ba5fa06fce987",
	"xp2p server mode":                "5ddb49d06969990c01c001f3e69b68189647a0e756d99c2a3a528e6656087313",
	"xp2p server profile":             "9a5acfe2705bdae49b2994faf7f42c4575a20085761b0d97ab1721ae38999694",
	"xp2p server redirect list":       "261750e95c7fad8063a4df729267dc84a21986a88fdb78d1af422286ef44f1bf",
	"xp2p server reverse list":        "43d44208ed49296f223d26e8cdb7489aaa89769e51e42ca2bc98faaf5e413dd9",
	"xp2p server service status":      "3c641ec683e048c3dd887af4ddad758880115d8c794ee1d0a7e59c351809a3a4",
	"xp2p server service restart":     "505e19f051839e0028b37dc00cf0a2e2abef727cff641fbb1d79418d9f9636d1",
	"xp2p server service start":       "55425e18329e513bbb75205b3e574aa36d508da14e9a97a92600d2240a8f1484",
	"xp2p server service stop":        "5abfdd03747d72cceb95b804072aace7a3abb266094ea040dfe652282d7ea30c",
	"xp2p server remove":              "f1fbf7bab3b4af4c3b53c3a66da95a571c4f76cd5d92cf5d0bf6e631111b50c2",
	"xp2p server state":               "92607ed559a14165c702112b57f202c8b960fa322495dd4dea558351239a09f2",
	"xp2p server user list":           "193b0bcc764f47e955c9a4dac73b3213842590e19ca9a7c4f3be94ea0e0f7f6b",
}

var humanPlatformBaselineDigests = map[string]map[string]string{
	"xp2p client remove": {
		"linux": "cd26ffa56db354024860603f29c39547727fc59a9045f2e49d45b15f9bc71b31",
	},
	"xp2p server cert set": {
		"linux": "9015a140ee7d4749ff6d3e37b2f435e43e8862820bf9e302f06a18d1e0d747f0",
	},
	"xp2p server remove": {
		"linux": "78c93050715e9f36a371952723815fc2400d0389b75e54de6b2011f03b84081c",
	},
}

type contractExecution struct {
	stdout   string
	stderr   string
	err      error
	exitCode int
}

func assertHumanBaseline(t *testing.T, path, stdout, stderr string) {
	t.Helper()
	normalized := normalizeHumanOutput(stdout) + "\x00" + normalizeHumanOutput(stderr)
	digest := fmt.Sprintf("%x", sha256.Sum256([]byte(normalized)))
	expected, ok := humanBaselineDigests[path]
	if platformExpected := humanPlatformBaselineDigests[path][runtime.GOOS]; platformExpected != "" {
		expected = platformExpected
		ok = true
	}
	if !ok {
		t.Fatalf("missing exact human baseline for %s: digest=%s normalized=%q", path, digest, normalized)
	}
	if digest != expected {
		t.Fatalf("human baseline changed for %s: got=%s want=%s normalized=%q", path, digest, expected, normalized)
	}
}

func normalizeHumanOutput(value string) string {
	for _, root := range []string{os.Getenv("XP2P_LOG_ROOT"), os.Getenv("XP2P_CONFIG_ROOT")} {
		if root != "" {
			value = strings.ReplaceAll(value, root, "<ROOT>")
			value = strings.ReplaceAll(value, filepath.ToSlash(root), "<ROOT>")
		}
	}
	value = logTimestampPattern.ReplaceAllString(value, "<TIME>")
	return expiryDaysPattern.ReplaceAllString(value, "expires in <DAYS> days")
}

func executeContractCase(args []string, cancel bool) contractExecution {
	return executeContractCaseContext(context.Background(), args, cancel)
}

func executeContractCaseContext(ctx context.Context, args []string, cancel bool) contractExecution {
	allArgs := append([]string{"--json"}, args...)
	cmd := NewCommandForArgs(allArgs)
	var stdout, stderr bytes.Buffer
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	cmd.SetArgs(allArgs)
	if cancel {
		var cancelContext context.CancelFunc
		ctx, cancelContext = context.WithCancel(ctx)
		cancelContext()
	}
	cmd.SetContext(ctx)
	processStdout, processStderr, err := captureProcessStreams(cmd.Execute)
	return contractExecution{
		stdout: stdout.String() + processStdout,
		stderr: stderr.String() + processStderr,
		err:    err, exitCode: ProcessExitCode(err),
	}
}

func assertReadOnlyEdgeCases(t *testing.T, result map[string]any, stdout, stderr string) {
	t.Helper()
	if stderr != "" {
		t.Fatalf("JSON diagnostic stream is not empty: %q", stderr)
	}
	raw := stdout + fmt.Sprintf("%v", result)
	for _, forbidden := range []string{"\x1b[", "matrix-secret", "PRIVATE KEY", "password:", "token="} {
		if strings.Contains(raw, forbidden) {
			t.Fatalf("executable edge check found %q in JSON output: %q", forbidden, stdout)
		}
	}
	assertNoCredentialFields(t, result, "result")
}

func assertNoCredentialFields(t *testing.T, value any, path string) {
	t.Helper()
	switch item := value.(type) {
	case map[string]any:
		for key, child := range item {
			normalized := strings.ToLower(key)
			for _, forbidden := range []string{"password", "secret", "token", "private_key", "credential"} {
				if strings.Contains(normalized, forbidden) {
					t.Fatalf("credential-shaped field %s.%s is present", path, key)
				}
			}
			assertNoCredentialFields(t, child, path+"."+key)
		}
	case []any:
		for index, child := range item {
			assertNoCredentialFields(t, child, fmt.Sprintf("%s[%d]", path, index))
		}
	case string:
		if strings.Contains(item, "trojan://") || strings.Contains(item, "vless://") {
			t.Fatalf("credential link is present at %s", path)
		}
	}
}
