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
	"xp2p client forward list":         "7792793313c9c352556e2618fdda9b9385af0c415483dca54e5131ae396aa0a5",
	"xp2p client dns-forward list":     "41d9cdbd6fd60e1679cce0ba6b85c860737302359a6ca22ef9648d2002efc479",
	"xp2p client dns-forward add":      "bed16a79f84e6028a2613c7e21685bc63c792c83d52ac3ea43315bb1306257e9",
	"xp2p client dns-forward remove":   "2e4062e6e2cd68141a35e74ace35195a44e9f74e3c0d17ae2e91eb591d469138",
	"xp2p client group list":           "acb5c816f5d00670f761a4571e05749aa3fcbb89ae86b398f8a44a9f9e03ef98",
	"xp2p client connections":          "80e395c8ef79767aad83912a0a6990cee5dea66ff613e73a7b13ab39e0af5639",
	"xp2p client list":                 "592a8221a355bbe214811527cb8a44434708cd217902086b6e85c07c4c3c3935",
	"xp2p client mode":                 "74279196a5d12eddbd730cb0d1217618ad1dc9d1c5c9daaf5d20a0b42ff486f6",
	"xp2p client remove":               "183eb108d0e0bb2604b190782da1d97924346b2ff9de8ee5e246c7d538576505",
	"xp2p client obs":                  "8452f4d2fd179d8a801672472247a8ad6644fd76d7560e500813156c31c9a417",
	"xp2p client redirect list":        "23679c9b4fab65938056509b09b2462aa85d73afd85b778ed0e931d0a0708ad9",
	"xp2p client reverse list":         "02cc9e6fe13603737d3f077410ec00d7d328467bc9856e66d8bba1f55bc2eeda",
	"xp2p client service status":       "f889acec13c3f10c9b2524397565a730fa9feefef01c0a70014606cdc13fb510",
	"xp2p client service restart":      "ee62e974d3f892e2a4b77854c832734b1b56dcb8f97e635dfdce3e96132f6e33",
	"xp2p client service start":        "480de957b080464af346169b41b9fba7b014de6771517edcd33c4b4c2250c063",
	"xp2p client service stop":         "2468176db6a31108e46534bcaf6ee9893dac3b6907e8e1293e1bad4a7838983d",
	"xp2p client state":                "e7ac080494df5457a1693b4be98cdd3a21193fd8bbe106f764971ca97d9f393f",
	"xp2p client subscription offers":  "89c2981425808cae048809965c6d0657b1120f8aa8b62c0fc4ec3f712b1d50b0",
	"xp2p client subscription status":  "fb6b766517dc3faa5907ed3984c574609628c75621895e905cf00f72f7dd88da",
	"xp2p heartbeat contract":          "f40c05e3d46a73d7e1445db6fedc953a65f8ee65af751ee730c4efe1dda81791",
	"xp2p nat-redirect list":           "081903ba26b147e0ceb235b24b33d83d28ca4a83e53f38e463a63f19b6730929",
	"xp2p nat-redirect add":            "7dc981252fbbfd474ac5d55974fa0731a7b1b384da13812981b79803aa805a82",
	"xp2p nat-redirect remove":         "bdff6e3b09a9247bdff4d1383c54a2cdcc2baa3f567b20ee0b10421459247dc6",
	"xp2p server cert state":           "fd7e2fc8f36bd50f7f73a32d78d7066d1dd6a1b7731521b8650bd98efdf657b3",
	"xp2p server cert set":             "fb34d3d8a29fc6ab5386a4ea088a578995bef5efd503c36ddb3ac0c1b00c5224",
	"xp2p server dns-forward list":     "41d9cdbd6fd60e1679cce0ba6b85c860737302359a6ca22ef9648d2002efc479",
	"xp2p server dns-forward add":      "bed16a79f84e6028a2613c7e21685bc63c792c83d52ac3ea43315bb1306257e9",
	"xp2p server dns-forward remove":   "2e4062e6e2cd68141a35e74ace35195a44e9f74e3c0d17ae2e91eb591d469138",
	"xp2p server forward list":         "7792793313c9c352556e2618fdda9b9385af0c415483dca54e5131ae396aa0a5",
	"xp2p server ha channel inspect":   "d72f286584aef315295b623bf8d90b3a99e75cda5eadeeb4da13a45d5a1a81d3",
	"xp2p server ha channel list":      "a4297e4291d6b025b1ba5ec4a43813a97af43a6f3eae533957f3fc9f71b65323",
	"xp2p server ha group inspect":     "328f32ecf0b3f0087a5fbfbb0d1489d7b0375b9e56e797ccb1bff513a024fd1f",
	"xp2p server ha member list":       "bcaeb607a7ad5a217b297e394b4b2d4b9943dcd9e30eebcf56e954cd15c59e34",
	"xp2p server ha peer list":         "fb2ec4c1cdffc54cdee942b83629494f66b3003916075ff8c871c8d36e14d7c2",
	"xp2p server ha redirect list":     "5e19ac26a007a0aff62ecd7a17e8c7a96c33c8874d9dee65779c9f82d60e7a0a",
	"xp2p server ha status":            "aa86027ba44c064017e5088cfa4e8a8aa92fe9a075578012ac5bfe2c0280bc30",
	"xp2p server identity status":      "002f6033ae2d2b7a2ca125c1ba054ab6aabfe9e22c0675a75160b1110e9492a1",
	"xp2p server communication retire": "87632bd5a8ab42c8936b838881c7049eca0cde3ab4072581323458d506273262",
	"xp2p server communication set":    "6d0b3883babcc91ac39054b81e88752237e6e37cadf91e847672be3e2cf38dc3",
	"xp2p server mode":                 "709bb3a6bcfa26e10f2ade45fbc6d4f149ddcd4891a5a01de01511c7552275f4",
	"xp2p server profile":              "581954cc84e54473accad4ff7af64b70d55e4d6e927400b77782876b0e12e8b8",
	"xp2p server redirect list":        "23679c9b4fab65938056509b09b2462aa85d73afd85b778ed0e931d0a0708ad9",
	"xp2p server reverse list":         "1cbe7dac6fceb84bc40b48e6aa343d028560f71df9d1bb90892587e7427a556a",
	"xp2p server service status":       "f9e41e6819d7660889c4df0371d49bd6645b863da91c62fc818f3dfcd71e6d3a",
	"xp2p server service restart":      "5b68a7f6d306bdac46b85208a78372761847ad554e918cae9edb8e3e4c7d2dd2",
	"xp2p server service start":        "a51f0b28c772e1daba0aa4b7df439707113f534367e2466f60d147ef17840584",
	"xp2p server service stop":         "10474aee22e2f48dd3e3d48930a026e6bc6815e1b1db3643ba532b2e92746ad6",
	"xp2p server remove":               "ce07c3626f45c83d5dd2d13bc8114e44e53f867a3f59497225a70ef8622cbd6c",
	"xp2p server state":                "b2e7c87279be9e14bc51bc92c9e0c1da88a52a94f521f2c4c20785a123b7e5fb",
	"xp2p server subscription disable": "be57f8f98d6b54bf0a2d0de49be71f2a2064ed4e3bfc006e9f4c393601d830e4",
	"xp2p server subscription enable":  "8597222b58de25fa1319c9cb16a3b691f80d9db5a27b3e034f5da0ee14df1415",
	"xp2p server subscription revoke":  "7d3d2ec68daa665a0629bc10b4b0cf3031eb2eef0fd1262a5da7f046610765eb",
	"xp2p server subscription rotate":  "ab117d5cd39670fa5c1663d4b3b53663eb1c37b2b5a71bf8104fc7bcbd014134",
	"xp2p server subscription show":    "9dbca99d432622a9d1fe158b182e8251c83972d8b4a3724b973a45575974cc45",
	"xp2p server user list":            "51f3634070f71ed6db5ea5fe040b96606089055a89778f4fb12a031548e3a156",
}

var humanPlatformBaselineDigests = map[string]map[string]string{
	"xp2p client remove": {
		"linux": "42832d228fc5dccf8514b889915d00fe2ad195a8ae0dfdf126c2e0b112b11dda",
	},
	"xp2p server cert set": {
		"linux": "8674891eaa560a70af157d4f5364f2a696ba540cbf7b438275cf9c399f440d43",
	},
	"xp2p server remove": {
		"linux": "f3e68d067f76eb9965edc8ce20d01cd1353defa669fdfbc3366a7fd2d2db4cae",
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
