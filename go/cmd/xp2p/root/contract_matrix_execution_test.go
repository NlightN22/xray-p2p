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
	"xp2p client forward list":         "150626f58cb27184fcf41a01a22cd1e529657e0160aa137044bf4d5206f742d5",
	"xp2p client dns-forward list":     "34a55051a8b4431712044fd0b97f4bae65c3e5a086e99951bfd8e3a6d139fa18",
	"xp2p client dns-forward add":      "4c0d9454620d83d9f396049876de163e388aedf2493c09fa8d14283dcedf79e2",
	"xp2p client dns-forward remove":   "05df1d0e5eab23b1c8a776be68a95fc057ef53b8db0bf1cf0b7e3bee7f2c0dd7",
	"xp2p client group list":           "dc11d898f905a2dd9cb78afabb94f291331b7bdb29023521a813a8140debe00e",
	"xp2p client connections":          "22378095613632542c7b75da4bcf7c7cfbd8b6a31f2d51d69a282f2e210d13cb",
	"xp2p client list":                 "e779e66c9ab8614caaf46e4f4a31f1db7f65f17a46f7834af35a140dfcbcb6a3",
	"xp2p client mode":                 "c065a8439ec1104670f12cfa41d4cefe7f164ca52eb19f6650757d2c1f9b1f80",
	"xp2p client remove":               "3e3a6dcc581d78cd7f86b489188420a7828482f2fe4a1f91c15a883652a1cf3d",
	"xp2p client obs":                  "3912d9c744624d92acd241ee62e87d5e056b4b425f85d0a61b84f052321a0f8e",
	"xp2p client redirect list":        "aeaa75e9fb05315a85994068a39516adfad72b666a6ab9db41f54aeae77ab645",
	"xp2p client reverse list":         "1f4a50c146297a2745bd857d74cc502595411e324dfac08664f2a0b18bb6b36e",
	"xp2p client service status":       "629c441118f493ea799f8d2d05e8bfe3c6ddf56cfd13faa0ab1e66b61f7d532e",
	"xp2p client service restart":      "882de0a6268e3439fb646eac37e5760145f7aaa8de87614c6bec4000cc19a3f8",
	"xp2p client service start":        "e8721d8f3eed9e1f1beda39f2b8c0e5b5e4af90d2125e418216b2b3754c68dc6",
	"xp2p client service stop":         "64bd28f6cec85740c9c0a0d1aab3408270f03bbc21c80ef69a3c22a35546ed49",
	"xp2p client state":                "95e2058139283ae722f1e6719b15166c94c565ff98b323478f3fbd0572d4ab32",
	"xp2p client subscription offers":  "cc901914a9e6b154ce541f3b138fd3847f29dbbd79d1762745f793b14080846b",
	"xp2p client subscription status":  "e8c0ff7bda01f58f74152e84117ad21b1c7bf5ae2e4be0c663dc968c3df397bf",
	"xp2p heartbeat contract":          "f40c05e3d46a73d7e1445db6fedc953a65f8ee65af751ee730c4efe1dda81791",
	"xp2p nat-redirect list":           "723bd0a3c116b12987f1ea2868bb134f4beae0851a7a88bf701307296030a6e2",
	"xp2p nat-redirect add":            "d2fc5510be709ad5922b5e3733a0db44445ff822c96482a7aa262bcd425198a6",
	"xp2p nat-redirect remove":         "8d48017e69386e6e23c5e79afa2c9b0935afdfe5c1838cd9f7648a9702d3c395",
	"xp2p server cert state":           "61d4dcee323c98686b33fd3f84e4378dc8436c36348dec24580c85f413873cbb",
	"xp2p server cert set":             "766b8dd4d7fd7928a5299c812bdcd6e1d42134848214e4a74bf91e230e953213",
	"xp2p server dns-forward list":     "34a55051a8b4431712044fd0b97f4bae65c3e5a086e99951bfd8e3a6d139fa18",
	"xp2p server dns-forward add":      "4c0d9454620d83d9f396049876de163e388aedf2493c09fa8d14283dcedf79e2",
	"xp2p server dns-forward remove":   "05df1d0e5eab23b1c8a776be68a95fc057ef53b8db0bf1cf0b7e3bee7f2c0dd7",
	"xp2p server forward list":         "150626f58cb27184fcf41a01a22cd1e529657e0160aa137044bf4d5206f742d5",
	"xp2p server ha channel inspect":   "f61ab950986851081f25a2d9c7c7aac092cd800bb0884346a6e8b6b38e1e8104",
	"xp2p server ha channel list":      "2a208193f0ea9c869d7fe730fec2f24eb324edba9b377ea061d15c10657cfad6",
	"xp2p server ha group inspect":     "f359dcb06e40d216ed93c42e43537003b59b60d48c9485d1b8d1cadf8eb6aded",
	"xp2p server ha member list":       "c685be851877971ebd17af7812c207102f521ff14531f6326ec86e6d35b75974",
	"xp2p server ha peer list":         "9abedb7bac653dfe6a23b21efc88ddcc0dad55065f562548671c27c5b3b7999f",
	"xp2p server ha redirect list":     "37a040b26bce26157e704ab3ee11818d4075cecf5f411526bafb0f53ce5441d7",
	"xp2p server ha status":            "60131d3cbc3be5304898aee0e9e1b6ca59572ac21b9be1dc5c6362da89909e19",
	"xp2p server identity status":      "5ac316e120b321cca549680ea32e0c44957b14887312a3017f3d1157744a03b4",
	"xp2p server communication retire": "a54ca21aa48760371e48119b919ae07eb41d85eb45b5ba949c1c6e6404a54432",
	"xp2p server communication set":    "680f8c4e23caf0c55bdaa141848918a689824a4a3a7a288c82383775e191d5a5",
	"xp2p server mode":                 "216c168d65b6368dbcb0d9b0a3c90a66b3eab627cd1edbded17799e3124538f6",
	"xp2p server profile":              "33941badfb2ccb57ae663cda4adc4350c46d71955ef5313a6d9e2fe0c2bfdaf7",
	"xp2p server redirect list":        "aeaa75e9fb05315a85994068a39516adfad72b666a6ab9db41f54aeae77ab645",
	"xp2p server reverse list":         "87ef9b7399647bed10854ee2fc08ddd000f7e4fb2bad399f8cf89ad306865ad3",
	"xp2p server service status":       "8bdb927ef820ac3aef9ce02a7862ff88d4ea1d3453f66c29f113bdb377da3461",
	"xp2p server service restart":      "df65c9cd6eb3af65d833e2c6c8b15d02ad5ac85ae343535eaf0740ff2b09e1c4",
	"xp2p server service start":        "d118065908f49194c873b4b759fd4bd41a2d6933210562924dda6c5e7450bbbb",
	"xp2p server service stop":         "d16197a914f1101e4a86d9a5f5cff9abcd261a3718c31b0f36b2b1bf4080f279",
	"xp2p server remove":               "1eaf42ea1d62a9a3f447cfc4c99475daf55a403851a3bd4dd329a45572471b24",
	"xp2p server state":                "29d7b5bdc01b44a618233651ab13e11902d3424f645d11f73f860d3aa1ba0d28",
	"xp2p server subscription disable": "7fd4468406ff62f9344eb5298941f7832ee805f64739426a2f837573cd68c5ae",
	"xp2p server subscription enable":  "6324db43e330610d61982319bf0ffe133fb2db08b61ecd77ca72a1c885ba15ef",
	"xp2p server subscription revoke":  "eb405e9391ef180a4dfadb0b88a19d2c5f4e0ea4531da123c242aa7313ed4cdc",
	"xp2p server subscription rotate":  "a2030abbca0c9485ed9fa43d95f0fc56792314f8397400cfdbdc49ebd330f038",
	"xp2p server subscription show":    "e75deb057e190c15757b2693a9c8a8dd3f862de29a1b4e64d7348fe69819fd69",
	"xp2p server user list":            "75ebfd345ef730675abe08d74533136fb183d4b8e08d64817ffa824c3ccccb46",
}

var humanPlatformBaselineDigests = map[string]map[string]string{
	"xp2p client remove": {
		"linux": "3a8557b505582b393ecbece85a92e42018e44a8a415c37cfc0ddc453a4b8303c",
	},
	"xp2p server cert set": {
		"linux": "cb303ca23b2d5c4e7501515e3224982193fe12fbc3a3ac8b8a5cfdaf73ca1b89",
	},
	"xp2p server remove": {
		"linux": "bc69e8c2c1ae74ba63c8c36bbe7e027c6d918a62995d68689388d8a14d344638",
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
