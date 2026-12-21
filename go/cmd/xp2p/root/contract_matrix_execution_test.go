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
	"xp2p client forward list":        "5dde88c7591e4705294aa9ef4855ac832a5ea6d38db1bb59a18944f141f77b7a",
	"xp2p client dns-forward list":    "f3e138830be168954d81e650b04f3a19b6f4ee2b04a8fa4d95d861926b63c514",
	"xp2p client dns-forward add":     "d90c89d13ba8c7c750d473039f355fc70a3dc3144ec72731ec737f0fab22fda5",
	"xp2p client dns-forward remove":  "296339099cd53e16a8fe266063bc5cf1b40c317fa8c5b89635693d8bbb32f3b9",
	"xp2p client group list":          "ed6a2aeb8dc971f6360f6169ff716f7916a37f642f023167f6977f131571a507",
	"xp2p client connections":         "543a923c07d85255409a8405adf0f88f2576a6ee926c4812e7709d662d94db71",
	"xp2p client list":                "13d2b02aa2e59c41b2ccd2b90a3b03c1b7b57b73a3f293544399b74e39cc9092",
	"xp2p client mode":                "554788b574f52a0e6b685775aa72c499a8178ae5cc90d4ddbe66e47cd41c0b7f",
	"xp2p client remove":              "c65206bd51f994631f6d4875cf0bcd0d23c989a51fbce7685cb8c069adc48ed1",
	"xp2p client obs":                 "4852a03c58d0cb8587556c8d92ea152d5847fae08817fa1de83b17435dda60ae",
	"xp2p client redirect list":       "ab7b0df365fa9ddeaf20976a2cf60decd91f32ad8e71adb75e6e059c9a3156ff",
	"xp2p client reverse list":        "059480783405b38715869054af99ecb63f6048c7aa893fc8ff10bf7e9789fdd9",
	"xp2p client service status":      "72df1fc77aa010ddd45aec92efcfce0b94a7f7a90992bd88c6ceb5ad8a68fba9",
	"xp2p client service restart":     "dcf0039846ed4344c101d67145d1d23084fbc0d234bc6ce2f96183ca68e43c04",
	"xp2p client service start":       "bde1434486f4fff5ae08cbe06a769a0e1c29bbc4a44b4755c1a1625120badd13",
	"xp2p client service stop":        "6dd4ac5035e7a0964b4814089fd9554fd2ec9f795cd1e4b4139736848b852125",
	"xp2p client state":               "21824d8072fc1c73f969b65e870a9fff26550ea8a963c95b48714036df8e1ebb",
	"xp2p client subscription offers": "368c1c56233b9cd3a01fd9eaba7f4a577ad3dcaec210a36c62dfb23ef8f730c2",
	"xp2p client subscription status": "df7cf9bb4d4933de1fe8163f22090b0d665bccd488de5129f5d604c6db427885",
	"xp2p heartbeat contract":         "f40c05e3d46a73d7e1445db6fedc953a65f8ee65af751ee730c4efe1dda81791",
	"xp2p nat-redirect list":          "b76a79b55df56d427bfd26a27271a778849c14f10486eca1805a7ac563ab2aa1",
	"xp2p nat-redirect add":           "e185f3c36846fb81036d2fda7a97ffffcc9954c0cabc857d4e567ae8c8134ca8",
	"xp2p nat-redirect remove":        "3dfb4224be1a23a2c7e30d33912ad4f0feb3d62f5bcf469379837a7b93625c58",
	"xp2p server cert state":          "75f63adb84eead95ad7ac396dbcf73ef8c96c9f3384974fd11b86cb0e50b31bb",
	"xp2p server cert set":            "dae9c3d51caf6c0cfcaf78315fb0576f577db71d880a4afbf8db642d3ae5d2ca",
	"xp2p server dns-forward list":    "f3e138830be168954d81e650b04f3a19b6f4ee2b04a8fa4d95d861926b63c514",
	"xp2p server dns-forward add":     "d90c89d13ba8c7c750d473039f355fc70a3dc3144ec72731ec737f0fab22fda5",
	"xp2p server dns-forward remove":  "296339099cd53e16a8fe266063bc5cf1b40c317fa8c5b89635693d8bbb32f3b9",
	"xp2p server forward list":        "5dde88c7591e4705294aa9ef4855ac832a5ea6d38db1bb59a18944f141f77b7a",
	"xp2p server ha channel inspect":  "b59cfdc03888b94e543c0887c2d3b94291819004848877c6b456fd68fef1b6a8",
	"xp2p server ha channel list":     "7b270cf81f94acd1755b727917885887adde408f6028f8584543d484ffda0c2a",
	"xp2p server ha group inspect":    "8bcfb35b7a8f2138218092e3280f2baa1ba7d0dff1630aba190f085e48fc0977",
	"xp2p server ha member list":      "afdf2ef85019a327f1586a5857692a3e357bbfa8b2d19f8ce7c53989b64f7778",
	"xp2p server ha peer list":        "9ad20e36b90b05ca73c99a15800a6564f3eb380bdb01e8099cb086d573b7eee2",
	"xp2p server ha redirect list":    "2779c1d89e50bb75de960c370a6adb6089adc9793110e60313295f5350c93efb",
	"xp2p server ha status":           "7717870854ca8a009181d949b486c1ba3c0f2879348541fccbe2987e676bd84d",
	"xp2p server identity status":     "282bc587588f665f5b65612024000e9a15c60e44d603e1daa7356fbe2586b22e",
	"xp2p server mode":                "b4343322447542bfa6c996c633b7ce031e0633bcc69ce1058567862944b92dd2",
	"xp2p server profile":             "58ca0a6ca58070b7550c2795d56a785b66e127c4d9ec3906099d4ee1e517fb15",
	"xp2p server redirect list":       "ab7b0df365fa9ddeaf20976a2cf60decd91f32ad8e71adb75e6e059c9a3156ff",
	"xp2p server reverse list":        "39032d88109a342d4c512075f9973c1f4c65aee6050df2b4f06e77f3262b4f4c",
	"xp2p server service status":      "e6c455c0d5e87f6f113eecc6167a182b216c2cfb62ca4801a4ceb72ae9bc321d",
	"xp2p server service restart":     "451a3a6565dab647b4e95fc78160343353757cc80cf0e1f69bc6211d4d0363ea",
	"xp2p server service start":       "0e0f278bf61487a18fb460517029d56b5acdca47051b0d876260dcd758c0c766",
	"xp2p server service stop":        "8a6494fe25be03e252ba23f3ee44c60be75eae81b46b97bca0275ca99ed11981",
	"xp2p server remove":              "9db7b4733cb7a9cf7f1431105648ad5508183454c10e9ec17c4d3ce1fc382acb",
	"xp2p server state":               "76e24bb107a7c726d30110c0e6f6388b35a2c8266e02f3de01d1c27a6cfd54a9",
	"xp2p server user list":           "f4bd5b094580f61e6721328cffe16804a62e9ebd09fb9210bfc1504b1db10b77",
}

var humanPlatformBaselineDigests = map[string]map[string]string{
	"xp2p client remove": {
		"linux": "683353f33f00bc6f299724b76e060d96ca07413f4f74adf368669180b2e1e307",
	},
	"xp2p server cert set": {
		"linux": "b3985fbe360352225bb31942602a62e22c72887c485fe762880249a8ce2dd8b3",
	},
	"xp2p server remove": {
		"linux": "cc550f401f19c23c5d8e3a3b2ffff6de93637a0bcacf87ff4de51ab383d33bc2",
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
