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
	"xp2p client forward list":         "6eca5b4095032153eb4edc58c76b0af21f253067edf8eb6bdfec5c780dfc2910",
	"xp2p client dns-forward list":     "2ea01c724e6c92626ae591f35c8f37bf9ca2a31da7e7c50853aaf14f1438b908",
	"xp2p client dns-forward add":      "a39ba09d969f357f1cb7e954573bfa8fcd5e8c7b41b47306e4e8d6d19bed046e",
	"xp2p client dns-forward remove":   "969c3b4812354c0233c71d1504667dbdbb2474ee0fbc3543afab161d70e917ed",
	"xp2p client group list":           "5d7d5544cc3f1bd7a81caf6ba869928c8491d9e573bbce537d24dff88ee9a441",
	"xp2p client connections":          "0a345a8296f28194e34a361904335617c4f4ed5a0a8a276122d8f1d1de8b2b74",
	"xp2p client list":                 "47c5490265e8e9f37af86eb99f330792b0f9227a5eb31318d4ecf0cb9dc6e987",
	"xp2p client mode":                 "c5bbd6e485602f553d9b0a8728353767947e32d32e03bbb548625669912c7a78",
	"xp2p client remove":               "1145ed6895b531c49444b0ed66bff0a3fd55653f04bb8c50257c08058f91f48d",
	"xp2p client obs":                  "ffd5ebe6d1841799a909bf0acca2bc31b72eaf212bcf31a21e19d9249f3d0a7a",
	"xp2p client redirect list":        "8459f0d25d08d7ddf2f48c7add5c4c9b4104728f5e9c4f04015954da5c484f7a",
	"xp2p client reverse list":         "73ba5b1e5a40f1900d8080b8595cfb6eb2b531574be97ded1276e6a894bd9134",
	"xp2p client service status":       "0db167423afa5176352de272f0780e16028a1776dcb0c37766b1f0540b0e349e",
	"xp2p client service restart":      "7a234e20a1a022ca349b85ca6f3855f3f182123515391620fd60f867f30c3b68",
	"xp2p client service start":        "b7da0d9e7b5b28a683415c9b3e267b8264dfabd1c9d5a4953b38faf80fdf9e9f",
	"xp2p client service stop":         "d8042dc8e710d4fb428a1708d29c375144b65a9295536981b779a81f35144cf7",
	"xp2p client state":                "9e08a2af9c2d4fa22c2cee8ed3f7a426d13a8b429f6a7571342db4927c001c91",
	"xp2p client subscription offers":  "8513631ab5914373d949fe125ba32b4774ff85f2d4419c47ed2c765cb5282577",
	"xp2p client subscription status":  "37e1f5ac1d655b8e084ccaf0227014ade8d803946eebfafeba7628306e09fac2",
	"xp2p heartbeat contract":          "f40c05e3d46a73d7e1445db6fedc953a65f8ee65af751ee730c4efe1dda81791",
	"xp2p nat-redirect list":           "15e2a001cc5327aba55d2cbc1567a0b4abfd5e25662c9ef377d3ba760826cfdc",
	"xp2p nat-redirect add":            "79fa1e52100c1fc6970d98a692cf5abc11e9aec70627fc766fab052d6c8e69ad",
	"xp2p nat-redirect remove":         "4ecadd6df4d35563b8e83d1a4d89b248d9fb10999bec36fda13e8814337e1683",
	"xp2p server cert state":           "0c156f570b0370bd0a560ecdcea19efaa26cc018fddcb7dcb47ecfd36e6b5d00",
	"xp2p server cert set":             "a6350803504a9460d74897bd4ee98092cb55b4680dcc3f81b945f58cdab34ea3",
	"xp2p server dns-forward list":     "2ea01c724e6c92626ae591f35c8f37bf9ca2a31da7e7c50853aaf14f1438b908",
	"xp2p server dns-forward add":      "a39ba09d969f357f1cb7e954573bfa8fcd5e8c7b41b47306e4e8d6d19bed046e",
	"xp2p server dns-forward remove":   "969c3b4812354c0233c71d1504667dbdbb2474ee0fbc3543afab161d70e917ed",
	"xp2p server forward list":         "6eca5b4095032153eb4edc58c76b0af21f253067edf8eb6bdfec5c780dfc2910",
	"xp2p server ha channel inspect":   "a77eb7ba530095b977b2f5bdcf4a2cf2f564c828fc3fdccada53129a15076816",
	"xp2p server ha channel list":      "1ee69b3f61303ca016b08890e579927047dffe97fab658ba3c518caef09341d2",
	"xp2p server ha group inspect":     "99eac51083a545dca228026102a257a1dc3604b03d03f94caeb40e671ca907a7",
	"xp2p server ha member list":       "e41cc952e72b858725259234e6c12ca7f6d3edc4770007fc780783c04ccb7978",
	"xp2p server ha peer list":         "0e8ad81c9599dc0715f3f36c6d5b0df89d9b2e3c3d16e2fce7447e12ea920a2b",
	"xp2p server ha redirect list":     "20cdf05b9600bb6210dc4be6321d27b1bfaf5a885c6e6910bcafb7947ee55d2f",
	"xp2p server ha status":            "788ce494d8da8d03b00d7b5344d1a2328358b7cdd7fd25de09fad2fc2f4fd721",
	"xp2p server identity status":      "0115c4fa8d180925d735b1e0c203ec0f990c37d1e2b9488fa40c17802903ede2",
	"xp2p server communication retire": "6de91c01c7db01f783e25e0057d350f828dc6c713aaf4ed880758021113c3591",
	"xp2p server communication set":    "7044de88551b16b9b29715cc95b9aadfaa341ad25d55679ac93985d37173d9d8",
	"xp2p server mode":                 "4dd2e57fda1a6e4f9dd44063b5fecd51b4f732bb1a771f34815db82978cae31c",
	"xp2p server profile":              "97a8d944c8c2bd9edfd551c04039d2fa346813f3d590d103f9440a2cef9b0398",
	"xp2p server redirect list":        "8459f0d25d08d7ddf2f48c7add5c4c9b4104728f5e9c4f04015954da5c484f7a",
	"xp2p server reverse list":         "a7cd902349b934d820c5a432dc6488f20fdc477cc7b6f114ebf8cdb04585862a",
	"xp2p server service status":       "1d7b69316b7c42d7f216b31f081b4a3f6cef079a986fc3eb77650b11ed8611f4",
	"xp2p server service restart":      "602bf7b94c7ea1f458f91feb156c2165372ef9625d1a0d7c1d5f2987a320933b",
	"xp2p server service start":        "e63c994eaf7f1ee2928abaaad08d238ddf4e7a8239d544c5a706b70872b88694",
	"xp2p server service stop":         "3065549471558f09436543a8cb43aa53d7daae4bbab92c4d3aa839756e75e56b",
	"xp2p server remove":               "93f886115afe9c68e563d98a5fa7836761277908e9b78828fe50bb4eeb8036c7",
	"xp2p server state":                "234aef5a194c985b61fbf08861e41184bb77869e67722f5a5879c6a7c60d8365",
	"xp2p server subscription disable": "c0477f9bf136ecc8d590f52239e0994ebcf1fcf7e9fac86195fe20faeec6780d",
	"xp2p server subscription enable":  "3a6ce16f5514d24acd07284394f3713f0ea5b7fdca8d121648d88427cd84c0bd",
	"xp2p server subscription revoke":  "1704cfc0f69184cbdf305d07c110bc42ca5594fb9510513ce0327b4a6181d292",
	"xp2p server subscription rotate":  "574104de0f79e90abe88c83f14bf811dda23999a4fe874101fc4189b5c828eac",
	"xp2p server subscription show":    "343d1639eb8446bcc5ce9eb29910125c6528dbf83fd544d061849f8e504e0601",
	"xp2p server user list":            "0837218d14ca5eb88c2f696779e2ad1c5996413c222ed71d7bb31515d3180e49",
}

var humanPlatformBaselineDigests = map[string]map[string]string{
	"xp2p client remove": {
		"linux": "df3ec04e71b7c29b45961be053efb2ddccb48c542743b24d051eb24b6e5ae326",
	},
	"xp2p server cert set": {
		"linux": "ed00aae4284cc277f557b3537d21a6ae21e835d4466b6ab4924ffffd9e3b0239",
	},
	"xp2p server remove": {
		"linux": "5b3db735886d95de10420c3ce3489ef197bfd9195a224c03861786b6674d0214",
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

var subscriptionTokenPattern = regexp.MustCompile(`/s/[A-Za-z0-9_-]{32}`)

func normalizeHumanOutput(value string) string {
	for _, root := range []string{os.Getenv("XP2P_LOG_ROOT"), os.Getenv("XP2P_CONFIG_ROOT")} {
		if root != "" {
			value = strings.ReplaceAll(value, root, "<ROOT>")
			value = strings.ReplaceAll(value, filepath.ToSlash(root), "<ROOT>")
		}
	}
	value = logTimestampPattern.ReplaceAllString(value, "<TIME>")
	value = subscriptionTokenPattern.ReplaceAllString(value, "/s/<TOKEN>")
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
