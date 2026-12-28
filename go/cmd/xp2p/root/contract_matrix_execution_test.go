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
	"xp2p client forward list":         "70e350bd5df1046f996a12d7d8938f2470aad0bed04bba3b0b895a3ad8c1dbb1",
	"xp2p client dns-forward list":     "2d7587821e0b47db87de196ed931c7ce81bbbcfe62c32f31a939aebd0e02c52a",
	"xp2p client dns-forward add":      "e1a114ae1bc96f8c3a176f8e5e45271d376ad19425521b2f72a134b2a7a32586",
	"xp2p client dns-forward remove":   "289be5e719acd3c1c6310ea61a616f98f8476775aac4cd9548f2d603323f382e",
	"xp2p client group list":           "54837ab4e081ae621e0b74b5a53804cfb4252ce9270de4adf21148798b2ec2da",
	"xp2p client connections":          "dd4b6ac7c509e194c1755f402a24c005bd4318e62a990cce41af1aeba6bb9309",
	"xp2p client list":                 "7cb8c4bf587a0c7f16e01b944ad497cb8b9b2370889e4e73a560382a5dfd752f",
	"xp2p client mode":                 "a8ba7a1f64c302479e8dc33c8bcc1f86638fd15d13322e53b3f2c99902867858",
	"xp2p client remove":               "6d8fdea524dd0f0078c83dde1329e9782949b3f6d1ee0752c8ee9d4f1098e552",
	"xp2p client obs":                  "39285d37845c4c84858e6e4d73b97632fd2508575c9d5aed008eb62abc2da7cc",
	"xp2p client redirect list":        "9c0a4102cb20a5c5af5f45684ea5d81a3d504e1a6bd595e56fb1257596fc8748",
	"xp2p client reverse list":         "75784381725e0b6f6717d0340b0651376bf20c172a188150bfa931a3aa09d049",
	"xp2p client service status":       "0b062669f20585ff2a75542f189664c5ff5c4912fe78b4acfd8eaaae52ea7032",
	"xp2p client service restart":      "b6fb8e002e18e8c4f461e978c47d83cdf754c9e36e6adcd2677fe91a9c585798",
	"xp2p client service start":        "c95d79ecb4724c1913134589cbe6877dec18ce59507f8a854ba249497bca20dc",
	"xp2p client service stop":         "fa3e83757dcc337d2eb1595ba39f48880151af4e3ea9387a6b0317e04b3283cc",
	"xp2p client state":                "d95b217c298635213b18328ac4527c5783d2bc80ce4ba8786778c957c20ba20a",
	"xp2p client subscription offers":  "c986ad549650892f895157153eedd82d79e6093cefb7dbaefe67e963b3acb5c5",
	"xp2p client subscription status":  "fedd72c3a0831f22fcaf92774d804e818f648d9545eede484936b69da24ce030",
	"xp2p heartbeat contract":          "f40c05e3d46a73d7e1445db6fedc953a65f8ee65af751ee730c4efe1dda81791",
	"xp2p nat-redirect list":           "0507211f0f1d3102de87741e0752510541beac3214297d2f9e528b419f49f15a",
	"xp2p nat-redirect add":            "612becca2b842d0f3f30c1ba530a1eb2e76e14bb778eac28ac96aecaadbf5e2f",
	"xp2p nat-redirect remove":         "ad0e61622abcd076281351437d08b6df27feabd57fed3a680df2b549f4e99623",
	"xp2p server cert state":           "5944df05e7ec524406d581b0b361617bcc4b4b1c0d43b19f560c960c0e8eb97d",
	"xp2p server cert set":             "dfc3d5efe68f488f87cedd5e7e2ba0c2240ed193bc4311e6955ac0ba54f08b3c",
	"xp2p server dns-forward list":     "2d7587821e0b47db87de196ed931c7ce81bbbcfe62c32f31a939aebd0e02c52a",
	"xp2p server dns-forward add":      "e1a114ae1bc96f8c3a176f8e5e45271d376ad19425521b2f72a134b2a7a32586",
	"xp2p server dns-forward remove":   "289be5e719acd3c1c6310ea61a616f98f8476775aac4cd9548f2d603323f382e",
	"xp2p server forward list":         "70e350bd5df1046f996a12d7d8938f2470aad0bed04bba3b0b895a3ad8c1dbb1",
	"xp2p server ha channel inspect":   "eecedde9b53fcae7a815de62210ac6d69d1b2750cfd8ae6d415536ac4dc28f30",
	"xp2p server ha channel list":      "21a4a2454df31cda30e2fb6aee6457269d8d5f6d85b1a621287951721c08344d",
	"xp2p server ha group inspect":     "2754d3b9918f7a2b09e8a0781f8939dc0c9dbdb7e097acf2ff8e1002428387af",
	"xp2p server ha member list":       "ca17b59246ae4cc2782212991b9167195293b953dd25643c0f86ac917329e0e3",
	"xp2p server ha peer list":         "78472b977325e4daf41d457b927059a49b24482b3668f21253fd89dea4b57892",
	"xp2p server ha redirect list":     "0d6f9305faa71164addc53c568d38966b7ce8c36aec3ba00f2c598f3d7ba4c03",
	"xp2p server ha status":            "27853b7612d35cffc9b643228aba0175e5c516765c7910dd186b58d21816c90e",
	"xp2p server identity status":      "adc27303f4547f241a56c555587df18e98ca634b7b7dcf5e387a16d192213578",
	"xp2p server communication retire": "28f722b11a473483c57e596f6eaa4c5c4ffc83a9aadfb159a2ae2de83f54f913",
	"xp2p server communication set":    "f71f1c1050dbfff3dbddac4d2317cec0e423caf35e0f9350745e68e3c268b5b0",
	"xp2p server mode":                 "f9b66ef7b8eb01bce8bf98c792dae847faa571e5800e9c2c02451cdb7a24f6ad",
	"xp2p server profile":              "7f8f5e4558efb8d3c8ea80408a3368f06607116b7fa483ea60769fc8a87c1f1b",
	"xp2p server redirect list":        "9c0a4102cb20a5c5af5f45684ea5d81a3d504e1a6bd595e56fb1257596fc8748",
	"xp2p server reverse list":         "5674bb495467a52d49133b4e0585148955823352d013917afa4a1110ef830a2c",
	"xp2p server service status":       "47d5d861f99c322c095676a17ae71c1466bb8a5d99f0a4b7acd8a174aca76e9a",
	"xp2p server service restart":      "6d27a5efa80af222e932d5d8ecced51846a9e761e2e46718f912eebf0d943c00",
	"xp2p server service start":        "850f83610e3597fb69eaa834211764b8b47bfba835f0fa33d6f9fd3f1ac34ae9",
	"xp2p server service stop":         "16336aec93d2979d0b6cf6fe834233f4a6f925a7cf86bec57ed13634cbf6ce5d",
	"xp2p server remove":               "4e974e1a189c6ec2293ce209f6c1e881c8eeb41fc7a7b117ca99644de939a12c",
	"xp2p server state":                "daea9b389cbb99c722215cef2c893db54ed54ff1ce25b8ccb8f8932a181ca3e7",
	"xp2p server subscription disable": "76cc01b314d350c24794b478615cfcf57032900c46415dbfefbc1d8ba432a086",
	"xp2p server subscription enable":  "1fa3fa27181c596f88dee2efbe8f3a4ac918da3df3b878efb3e69edc2db0c72e",
	"xp2p server subscription revoke":  "26b13bf8f17f74ecca99d4fdd9597ff613e1e247bceb84eb144eef14b3c82a6a",
	"xp2p server subscription rotate":  "86cafda24768358c69fc88662e57a41f8fc1d700cf5de434fa12879e387d8efe",
	"xp2p server subscription show":    "96c53b0977283162d9f49927143fe42bddb10ab44fa055943db49bb01379bfd0",
	"xp2p server user list":            "79fbe8b8d4e23e9966f4a6bd5730df44fbb9b1352984b4eccb92f0ce0b386c28",
}

var humanPlatformBaselineDigests = map[string]map[string]string{
	"xp2p client remove": {
		"linux": "f68a3bb0461381083091b347af5f3adcbca6ad18eb907cc2196d03b632fba372",
	},
	"xp2p server cert set": {
		"linux": "430eed3d669c7ea414b902261af3a1dcaff1a6548e87fb9af5df9bf1c4589fcd",
	},
	"xp2p server remove": {
		"linux": "426ae42c1ba88a7d4b627ab46f15aa8250fc02de4addbcb50b5264ead9462afe",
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
