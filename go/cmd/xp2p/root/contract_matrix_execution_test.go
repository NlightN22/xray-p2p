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
	"xp2p client forward list":        "757b2ed752e60f0c0c747b8d8728a916a7690155c9bd65873dc88921b17d1141",
	"xp2p client dns-forward list":    "ffb0893b98570741db280ebc3178ca096b3206464b4d79b84b004def5edd89fa",
	"xp2p client dns-forward add":     "4a08cd55882108cec90fc9b3466fe9d0e0d60cd17d6a97f2fed4fb6c5cf45c6d",
	"xp2p client dns-forward remove":  "6982a158ce0743e6a5200af7ee42a94e72e7ca2197e20b70b3f49c146531f9e2",
	"xp2p client group list":          "5a66cc6b7dbb25aab50d9163255a4700d21e3da282f4571bab020e25a83cd361",
	"xp2p client connections":         "614992f2072a273a1d1c960cea3174c8257cc7ea63b4925b6f2dad5cace3126c",
	"xp2p client list":                "4194f44e217f0895208ebe425528d20021abbbad326c254e97dac88bd52bfe64",
	"xp2p client mode":                "5554d3d24a7caff099edd3a80f4a2a3ec91a33e8a2ae4154c846d2b8d385ec1c",
	"xp2p client remove":              "f9d690db4606ae96e03d52233dd45693b8c37060c6e085e8305126c2672a57c2",
	"xp2p client obs":                 "b5ccdf3336765be5ecca375cbafa9896fefcf66a6b9a6949ff5d415c85aabe93",
	"xp2p client redirect list":       "841f729fe462b9aa74ab3fe65cc010a2dabd8b49a08f212857c3eca238ada6be",
	"xp2p client reverse list":        "ec473381531e7b9ff2024c4bb34c03885284be8156bc677338dea67adfaa65e5",
	"xp2p client service status":      "a7b4fccdf468316748e75bac94c0e3837a0da95ccd0ab87a27dea4ae99ebe4fd",
	"xp2p client service restart":     "a16bb6e63436f4d466f44a6b6236ab928fbf468c2272c29a6e8abb35ac44de93",
	"xp2p client service start":       "725ecc1b67a526a93cfe0d9ffef21d391f0372f250387e91d2866474f7a56f68",
	"xp2p client service stop":        "4ea3e122941d9d3ef4479b466e8185ccd0be314a916a51ccaba149a30cdf7bbe",
	"xp2p client state":               "04a0651586bc1b478896cdf42c58572e9a0312e556fbd35809e52728e602cbb1",
	"xp2p client subscription offers": "a254189582be941fe7cf50d5081187160ac926bd2f4141d8ff39e0d1c938984f",
	"xp2p client subscription status": "a45521b78b087af2156f354feed5dd2ca3fcd082c2be27c5767c59b5e2cad85d",
	"xp2p heartbeat contract":         "f40c05e3d46a73d7e1445db6fedc953a65f8ee65af751ee730c4efe1dda81791",
	"xp2p nat-redirect list":          "b1c5addbc8818d2ec6f5992517b0d1c18cb423de9667c8f665ee4eb347f9c66c",
	"xp2p nat-redirect add":           "fcf2d82bb01f7cc805cb2cd3105edbe01770ec26407211e66645d88c8d6b2134",
	"xp2p nat-redirect remove":        "3d3287804d461d7b224c480612d0202ee27944fc106a6f36dcff6ca530f8216e",
	"xp2p server cert state":          "d5614abb6887d2eb37ffd75a09c9a95a6e9adf5ff35ae13bd0014865c18f13ec",
	"xp2p server cert set":            "954e497feaf37e41734cfc934c8c8000f0f9a4944954caa302259c4a00113e4f",
	"xp2p server dns-forward list":    "ffb0893b98570741db280ebc3178ca096b3206464b4d79b84b004def5edd89fa",
	"xp2p server dns-forward add":     "4a08cd55882108cec90fc9b3466fe9d0e0d60cd17d6a97f2fed4fb6c5cf45c6d",
	"xp2p server dns-forward remove":  "6982a158ce0743e6a5200af7ee42a94e72e7ca2197e20b70b3f49c146531f9e2",
	"xp2p server forward list":        "757b2ed752e60f0c0c747b8d8728a916a7690155c9bd65873dc88921b17d1141",
	"xp2p server ha channel inspect":  "7da897f275e9939c2dc2272cac85e263464773438f2b03077b7c080f2b94640a",
	"xp2p server ha channel list":     "2416c8b799dc686a768d3e6e0f23cc911b32d34804516ae6e3fffa65dba14f8b",
	"xp2p server ha group inspect":    "807b38c06c8ddc74b148d390280e661a4a0ab6c6b0bc7fa6ff26f59407b55a7b",
	"xp2p server ha member list":      "03f2bbaa5374fdf6973a1a55384046112d32e05ba9ae06ed5771e2363eaae3d7",
	"xp2p server ha peer list":        "7e9d59c1125ca19f2c2af60a2a5116d44c02c771f1650fc551bcc452a058dc4f",
	"xp2p server ha redirect list":    "9915cd46c02647c84c10ccde60a8c6913dddbbcc8c696059ad99b12d68cca908",
	"xp2p server ha status":           "ac113e4296f4361445d5aaf5334c15b2374ec891b2be8d9531c407e6ab777108",
	"xp2p server identity status":     "d24b943e386ccf58e23f495c14fa33f9002c0eb44b3c39f687b400d4939d7c3c",
	"xp2p server mode":                "ae8d127c1717cd6ac492368fdad4343438049232271a006987ff9471b961afc0",
	"xp2p server profile":             "595bb57e59a3fdcbd4c20ff4851ce97a7c6070fe8fa12bc0db0cb68a5a098363",
	"xp2p server redirect list":       "841f729fe462b9aa74ab3fe65cc010a2dabd8b49a08f212857c3eca238ada6be",
	"xp2p server reverse list":        "23a8d8aa36bb51636e1bf1ab062efa7c3fbf7475958ef2efc872cf19df0a2362",
	"xp2p server service status":      "29b434827fe7f60fe1e19e83d8c0a7417c109261a36903dd928cc394f80baa45",
	"xp2p server service restart":     "83fa3213917c62eedfeb0fcb63992a3cef835edee19020e4305fc1e0f9b7ba7b",
	"xp2p server service start":       "f875dce65323dcec0d892a02ef8c798cddcb68beb6beb574b6ed37fa0b0aa09f",
	"xp2p server service stop":        "a960ead932f362b50627f5f9195b7b91d59b99f9439282d9f0eb9573c196fcb3",
	"xp2p server remove":              "286c25fa9374bcea795ca27e7bdcb4632dd1b1efa8f5c1a10aa56ffa6f7f4ec2",
	"xp2p server state":               "92463e348131da5c0981bbb7c481b8dd664c1ed9b946eef79e0d062789a7be95",
	"xp2p server user list":           "9ec0edb020682f7240dc0eb472f3feb125f104dd4c7ac600d4b7c2cd2e8d23d2",
}

var humanPlatformBaselineDigests = map[string]map[string]string{
	"xp2p client remove": {
		"linux": "a269e532ae2a44c9667380771b5f866b8c3b7639f5c6041e0c1fe784f098e9c1",
	},
	"xp2p server cert set": {
		"linux": "e94bdb906dc9e34f0380e69780735dc88d9940f6fd12aac634eb4ae95019830d",
	},
	"xp2p server remove": {
		"linux": "0770f243e787bef2291bd6c59381176bdfe7059c238a4cbc4b5bb5d80c5f0725",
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
