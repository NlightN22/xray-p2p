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
	"xp2p client dns-forward list":    "6bb380a340348960522b2833d13c7f47dc6ee527320c4824524986b812e6e28b",
	"xp2p client dns-forward add":     "0bf597006b87d5a5284e86c1fdb38bb7aba23cb8b7c18b670dea1708c0e70363",
	"xp2p client dns-forward remove":  "e47d0f0fbc769dc4bc5792f8b0abbf2503024986e68bd614059d4a864c6e60c9",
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
	"xp2p nat-redirect list":          "e06f52b42b7b1f13cea28a00c162ece9ca16d88b86add145cc6b43b7c93f02c4",
	"xp2p nat-redirect add":           "af7a5e8fbe56e47b575a6cc7534d51aa9279797c980ce61682b7a08948211fa2",
	"xp2p nat-redirect remove":        "674b39640f88c552dfca76a4ed3dc3e9dacbdf1baf209341c56e9f8cf6acdf0e",
	"xp2p server cert state":          "b5a7fa65293ada8b7e53e1aaec5af341e3a5c6cc0d1f57b81cc2a521628b6537",
	"xp2p server cert set":            "5f6d509889f394332271abefecd3ac6893c426e4f537d184b3144aaba96f6015",
	"xp2p server dns-forward list":    "6bb380a340348960522b2833d13c7f47dc6ee527320c4824524986b812e6e28b",
	"xp2p server dns-forward add":     "0bf597006b87d5a5284e86c1fdb38bb7aba23cb8b7c18b670dea1708c0e70363",
	"xp2p server dns-forward remove":  "e47d0f0fbc769dc4bc5792f8b0abbf2503024986e68bd614059d4a864c6e60c9",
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
		"linux": "5bdcc01b6965739c1cdb88a3f49d5a530d10e901c46ed7388556be468ea9bb5a",
	},
	"xp2p server cert set": {
		"linux": "4f59d6edd5947c12e220b6ab9f408083e08ac6fb86117285f2843b3a5aae10ee",
	},
	"xp2p server remove": {
		"linux": "6373d6a355a200f7a8aab3ea5e48ae0ffe60004add5cc6d98582a395b977555b",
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
