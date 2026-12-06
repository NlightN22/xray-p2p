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
	"xp2p client forward list":        "762e2e6a4300a60ce5a7081b86eab55d838628ef9140769d5994f467983d3fbc",
	"xp2p client dns-forward list":    "80f033eda2b6b1da9801ab2a4bebd2d509b4772b2a798e2c825ef8d916243eac",
	"xp2p client dns-forward add":     "ae25692d84fef846e02bd646427f4641a1123c2a36cd2398e314f95a58e9915d",
	"xp2p client dns-forward remove":  "6df2532a061e06db752264fe6de5d4b053f7a4f89f90b9831a484b3b93d539cc",
	"xp2p client group list":          "a0facdb8b10c7323868b131c328af60d0f3c5d240ea23be5d31d271f14f4a532",
	"xp2p client list":                "4dbe968bf85a9df07f61402d1d0706eb5876bde36c554b1effa00222634517f3",
	"xp2p client mode":                "c5a2c54611413945e7cf33edb2a26e3378af5bbcc393277289597bfeb4eb1fa0",
	"xp2p client remove":              "b6be867edd55d27f7bd7a701cd0f3b1e189573d82be1b6612c83d9761dcbcc0f",
	"xp2p client obs":                 "bb102519f51d9541669e0d208b65e056950770311b6098a46a26df1eff0cc482",
	"xp2p client redirect list":       "4b2b227b81588d8fa1f35a6ec9956ce3692e4c68422ca9650cefc5b759e3f04f",
	"xp2p client reverse list":        "d2ee40716a89ed3ba613327b434efa855d4dcec65fe2e86b46a98e0865acd6c9",
	"xp2p client service status":      "aa008d2e3f8877a00a3468d322f1acebaacb4ad5d5c9a1a3b9878793716302da",
	"xp2p client service restart":     "90b6903a5cebf116d8a1959b91d183b62cce0da0fde2f88c65a021566a8060f0",
	"xp2p client service start":       "bccb31acaedc87f95aa2a9c130641bbf97ac5b3cf3ba7fc6a5aae6952d674d3d",
	"xp2p client service stop":        "e8f834d7903f0f21bf81370443d53eb930a5660b10ccb21237f73ca968edb81e",
	"xp2p client state":               "e913871679a0dda4d331e5a23850b5884503fc1994862f2c6db342872ee1e4b2",
	"xp2p client subscription offers": "0505790b6c90e756c59e5e2693d6a04a23298e9751e7ed70cd1c3950e1407ae8",
	"xp2p client subscription status": "ea134451a4a8f0a61545b3b6332ce0c596303a80dfae85be19be3485ce8f4789",
	"xp2p heartbeat contract":         "f40c05e3d46a73d7e1445db6fedc953a65f8ee65af751ee730c4efe1dda81791",
	"xp2p nat-redirect list":          "c0d666d28b26ab369be24bb928980c1337e5f829f53a4271c585844604f9f81c",
	"xp2p nat-redirect add":           "d8541eb3e5ce3e8fdb1306c2f86fedb52b0939020d8b39aeb689245a6f6b888d",
	"xp2p nat-redirect remove":        "30e97e70cf3caf3813bc7d2f770f852da490a59b797110cd4225bc66e9417eeb",
	"xp2p server cert state":          "b7c74335f6cfde9567d42060b059a866e17b5548cd604c7081d65313d30f683b",
	"xp2p server cert set":            "c4da437d14472897727358143e906e508c95f2e095a9d049834a8193586b81b4",
	"xp2p server dns-forward list":    "80f033eda2b6b1da9801ab2a4bebd2d509b4772b2a798e2c825ef8d916243eac",
	"xp2p server dns-forward add":     "ae25692d84fef846e02bd646427f4641a1123c2a36cd2398e314f95a58e9915d",
	"xp2p server dns-forward remove":  "6df2532a061e06db752264fe6de5d4b053f7a4f89f90b9831a484b3b93d539cc",
	"xp2p server forward list":        "762e2e6a4300a60ce5a7081b86eab55d838628ef9140769d5994f467983d3fbc",
	"xp2p server ha channel inspect":  "bffa053db3647500a2f19672457b10f29739050ee1c1b6e714e5317bf4947e22",
	"xp2p server ha channel list":     "88decfe614c221f6d5a686383e97b7420c7e69864cf203d5f2ae1f4c0d70d7ed",
	"xp2p server ha group inspect":    "0ca58aebcbfdfa696a7c9c9fa505540088a0ddd001947779d9b5a94b743c5636",
	"xp2p server ha member list":      "9eb51ef42070269b3e6e8e5774c767553aacb5d92b34e0fa923c5b530e782d74",
	"xp2p server ha peer list":        "e22c7ad08075f120540effae4bcfe0f37a457f167a3328803bf72b5016374bc6",
	"xp2p server ha redirect list":    "f7cb07c35a38c2301dee531ef84088b1176cebea800cc81ea9f885b80e85a099",
	"xp2p server ha status":           "ea1ab3f4644d79da434d22a2631ffcb8d5d184140648dd6503c9be9c99929d63",
	"xp2p server identity status":     "e927778bd2cb86644bbbcfea20725831fdc5469dde93b76baaa98929b96dbfa7",
	"xp2p server mode":                "0da74ad0c897f63c84ecc2dba2bb83c6778537a31019eb945c78311340957d8e",
	"xp2p server profile":             "3a9c40086e62fc20dd67810785949ec2d325acf51df09a05066f7edce1092291",
	"xp2p server redirect list":       "4b2b227b81588d8fa1f35a6ec9956ce3692e4c68422ca9650cefc5b759e3f04f",
	"xp2p server reverse list":        "92675ce0d110395be3520333b4b866d6dc5b532faa17aaad28803c8e81b0e46b",
	"xp2p server service status":      "69f3fa5b5c513b77002861bc7e707ecb0933e774721d43eaf18a3f609e8191d4",
	"xp2p server service restart":     "6b260835cdd05cda45c3f6092ef0f731065507c03a4463aa0874ba1fe9277b4a",
	"xp2p server service start":       "146104c090503fd974a4b40914a107fe5e6f9152b5ba31578df54fe7b20afaec",
	"xp2p server service stop":        "ec82406689fb68e1287c5770bfdff6733639a5b518200ac69e65f12df5a2e931",
	"xp2p server remove":              "c5b0f4cdb6f9f21561d9dba8ae4727d60bcac322dbc1dc094f7ea7373c4dc3f4",
	"xp2p server state":               "28a1dba0adb36be051783eefe8e71e3d4da63f8c2c0abdc219972d8f52fac030",
	"xp2p server user list":           "22553e4f0abaff3cf80bc6f06fa5b160c82f12117985e0b45b641e0a6cb262ea",
}

var humanPlatformBaselineDigests = map[string]map[string]string{
	"xp2p client remove": {
		"linux": "cb1226f964e9ee7b6f49fd439f7407eeaf7d4864ccf17ca0108cd8d67b7cf09c",
	},
	"xp2p server cert set": {
		"linux": "820dd90fce02385aa47177d75bd78eda56b968f4b985ea65640d4c00139a275a",
	},
	"xp2p server remove": {
		"linux": "528470fa6a7f78c7bdc708f8c533609248498ab63b109861c5df9ad32cae6e3d",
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
