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
	"xp2p client forward list":         "27be8963bb259f7562035e7106559af35318a02dc3e60dae6b18619e76828216",
	"xp2p client dns-forward list":     "bdb3dfc2f118bccb604a6b4f4896757cc96a324310475c4664c07dc752a30423",
	"xp2p client dns-forward add":      "847f74dcddeb9266f95f78f409f62ba0e0e77c078976eecfdee403cbfbd22416",
	"xp2p client dns-forward remove":   "c65e04e8b7dd8c6cd60d9ca365efa94626a0af83b18a85e1909e425e942d7f2f",
	"xp2p client group list":           "c9e2b779af1d7b3e3db87463eaa6658ecf16c9ad073108428c9df913f6f6e40c",
	"xp2p client connections":          "d780bb03672b15c1a92a89853aa40f9377d220d7344df343c21e07ee8b3d52a7",
	"xp2p client list":                 "0ab6d6b00e72ab3fd9c39f36fb1450252a3680a44c55c43a49b5327f74ae92a1",
	"xp2p client mode":                 "f0581f8b860fa7b857ca38e6ec6e801de2a61eeac9ae718906296e5cb8217e3e",
	"xp2p client remove":               "f4ed3332a61a115ecaddfca880009e5f3fbe724adca966029a809571c1468a25",
	"xp2p client obs":                  "b5543581100881625d0bf3b4302d3745a89a13b11de4a0a1dd1ed2a8fb040d9e",
	"xp2p client redirect list":        "fcfa8bec526d77e68a4f4ba5576b8999429363962d8d22ee652b95743899c8db",
	"xp2p client reverse list":         "cb8795402867022b08aa87d267b91ffaf819701f8f69ff3067b512e56e2bf0fc",
	"xp2p client service status":       "77e562632b69cb73764f1daee7b024c6db3717010845a5da1e75ad53214d0cde",
	"xp2p client service restart":      "6ecda74c6c18e318c06164854e3f478d5a87a5cb3beba528424a2aeaf03d31c4",
	"xp2p client service start":        "c94ed34fbe48006aa05df7282214ea8ff33194a8dae50840d7a8996d4dfbfb6d",
	"xp2p client service stop":         "fde89698948a8adbb9269916afef6bb14ad01caa79811199eb1eb69b9a25f530",
	"xp2p client state":                "79dac516fbfe0aee4d0aad355e2f7202178041657cc435783bc925ce8ade6a99",
	"xp2p client subscription offers":  "5770a7ff0ea965f8d946240af1a10c6352a93e7c620120872aff79c3a312ec53",
	"xp2p client subscription status":  "2d8d9dfbb9728c9a1e41008be355dbf2841a15f3b0ad58cafb8bb0f7b98cc077",
	"xp2p heartbeat contract":          "f40c05e3d46a73d7e1445db6fedc953a65f8ee65af751ee730c4efe1dda81791",
	"xp2p nat-redirect list":           "88cc600f5fd1dca369a0b8829d08a9c2f617ca485eca69ab250128a534db71d1",
	"xp2p nat-redirect add":            "48ac76618b34d4a050f1c9921671d00c2215e7fa1855b070fabb9b6820b8cf43",
	"xp2p nat-redirect remove":         "435b052df3c6bd2d5e76efb68c3682142f1fd67f5066f345881fae397ad8a6da",
	"xp2p server cert state":           "8de54bc62a189c2dd3fee353d4b4b2e89bfae3fb7dd6876673c5fe73fbc47652",
	"xp2p server cert set":             "ff56de41586635a6581726fa0ecbcac2d4a131f4fd726eb4891d0983c4b812e3",
	"xp2p server dns-forward list":     "bdb3dfc2f118bccb604a6b4f4896757cc96a324310475c4664c07dc752a30423",
	"xp2p server dns-forward add":      "847f74dcddeb9266f95f78f409f62ba0e0e77c078976eecfdee403cbfbd22416",
	"xp2p server dns-forward remove":   "c65e04e8b7dd8c6cd60d9ca365efa94626a0af83b18a85e1909e425e942d7f2f",
	"xp2p server forward list":         "27be8963bb259f7562035e7106559af35318a02dc3e60dae6b18619e76828216",
	"xp2p server ha channel inspect":   "361f51f10e77a6e6220fc8b77a1292ff5c6041f71a56cea7370e43b683638035",
	"xp2p server ha channel list":      "6f38ec80d1466b1148259bffbc89ed0c9ec93b0538907d87ccab2eee741f8a18",
	"xp2p server ha group inspect":     "55093619b8fb934f361bab20532510f3fea423e3b2fd998ba3b3f352830a4083",
	"xp2p server ha member list":       "fd04ac91d6971a5c240ddfc0f0ca8f05e79dfdf2b4f73f0c0484f567aaea9215",
	"xp2p server ha peer list":         "d864493db335b0b89583cd000b23254757b3cc8d7ff45709cfb2bebd5a71db49",
	"xp2p server ha redirect list":     "ef61973ddf3bc81610bbb7501890d538edfca29da404ef43712f8c5b457f0c8d",
	"xp2p server ha status":            "d0d76f97e7b16622c23fc383a1c07add15a93f85764ae43c98e8666fb1e9272d",
	"xp2p server identity status":      "909920d8ed11fbfe4283d2724169787534e1c7c8ea997f12dae877895b22f2d6",
	"xp2p server communication retire": "6280e3e930c0583523472c13131660fb1b21303bc44b22c1a6c3f1a3d41ca5d6",
	"xp2p server communication set":    "0840ca5ef4a158ef48a37688f780cc3d9b328ab7e0b4c02d94e64205f1044ab7",
	"xp2p server mode":                 "a1e5d7e361b45c31e9eccd90b54a879bc35f887f74f14e641b4f6d49b0ca193b",
	"xp2p server profile":              "a071220bb34de6dff5c142326c12023532280ab1d2a613f49d17980941aa0c40",
	"xp2p server redirect list":        "fcfa8bec526d77e68a4f4ba5576b8999429363962d8d22ee652b95743899c8db",
	"xp2p server reverse list":         "2fc7fd0a78e29307fdc4e691a5a67c7314f0a9a4905760d0e580ad2afcab3c45",
	"xp2p server service status":       "faf8c43de066e2d0c6e66c7e6a379e94d0f186b84015280bdd6b1bb896bc2142",
	"xp2p server service restart":      "98504b5f60d90d122a7456af963a2cf0e8d5e9e6ac10b3b5871fcb986bba2710",
	"xp2p server service start":        "81949a55178c12a6caa9eb8a5a7e66462667d7f59c643fcc18145684cfb26674",
	"xp2p server service stop":         "101be37518cfcf226623be02820a142c068b2aaf126f8c2c2494acdbe3c723cb",
	"xp2p server remove":               "01768b9a783e778c999beb84e2e216ffd92ea1c581fcc149075bde00b2fa03f5",
	"xp2p server state":                "6d72c69e348dcee1eca6a44dafc6d255aa8a00e5600b26d5d1bfadc6a705987f",
	"xp2p server subscription disable": "22b2526e24e0c776ae08f9ac0727280e73a5cb96fa785053d6f28e5e266abfec",
	"xp2p server subscription enable":  "cc98ae9de44cb7cf959aa5abbe8b319378e3339774200217fe7c70a0e49adcc6",
	"xp2p server subscription revoke":  "0feaf5f6de3d23b690e5c9757783a6e65c8c371af64dc5ba513fe170b90d5f5c",
	"xp2p server subscription rotate":  "f994bcf80e32b2d06a68ec091d76f40745e7b7e4c76d46aeb3a203d21e66462c",
	"xp2p server subscription show":    "f45f5c087c3bf86fd166fd52679a93e82c58069593fb0a9c6c978d3f7b4420dd",
	"xp2p server user list":            "beb02ac8449bf84469830410338a749014af314f57ce49c5a09317a702bcdc7a",
}

var humanPlatformBaselineDigests = map[string]map[string]string{
	"xp2p client remove": {
		"linux": "2f4dcfafc245cb133d909dc3a84d1e5f47932ac2e67180e3cf84877a78e67db7",
	},
	"xp2p server cert set": {
		"linux": "119dcdba124280867bcc5e70396acc2cf56d264a171732af74c9ee063644ab25",
	},
	"xp2p server remove": {
		"linux": "c72759a4da81230834431ec977f085d5d9f17b10a240f5bfe489ca821416774c",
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
