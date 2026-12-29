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
	"xp2p client forward list":         "4fd65ede26026b6969155a4b2494d693fd0a5be944c5bf9fffe9f33689d6abaa",
	"xp2p client dns-forward list":     "eceb3c3b97d9f583273e1ee90c3aa5bf465d51e2d764240e0d4812f35e21de97",
	"xp2p client dns-forward add":      "f68ac92f26771ad1f2898e7f8a6c036b29612664e7fd6a0e92e6357255a8a8dd",
	"xp2p client dns-forward remove":   "23ce757d574b35ea310cf8746a543dfe9ee447add1188f6d50f325e2f8051cb3",
	"xp2p client group list":           "e9d69fc221c6b52b2acddb4183aeb17d527cfb376d91d1178e9e7168322db4bc",
	"xp2p client connections":          "d08e430c3610667752b790fdd64b4fd217ed119a675ab03618424e57ee770a66",
	"xp2p client list":                 "98e050e769e101ceeaf342689bd6d76186fe3d944652769bc4ec2c8e7325e44c",
	"xp2p client mode":                 "8d5c9829979d3f5d00f7304d7b64c045419c9504f445adf7eb7afcee1c06384e",
	"xp2p client remove":               "605474ef1e0b72276c1b8cf9afa3172533b2c03af6903c62b7b783458d2eb9b4",
	"xp2p client obs":                  "8fca31315748757060ade349c5878ab1c8571187eb4e92369c735e4b7436c3f0",
	"xp2p client redirect list":        "e378c5b5792a457fb1b538d4ed68bed1dda29303062b362b27bc1197b2f25ed8",
	"xp2p client reverse list":         "5c43ef8a354dc30e4ee6f9073c8fee392d23a13b620c77da688ad6d9182fde19",
	"xp2p client service status":       "3696215642053ddc5f22145f9d95d06bd2fe5384bb76bc6c97797cec93342afa",
	"xp2p client service restart":      "97f7cb0a11e7959334b54a0f41a93780d8f2a8a610fc7d2f06e70a4e5d167e1a",
	"xp2p client service start":        "7c3d1ee268d52696596a311b0ec7182ba61c8c4e8d6cef422a040d2f5f19425e",
	"xp2p client service stop":         "647af3bf98372ad11596c28c332b65e9218aa68808d6e531ac3bded59b674239",
	"xp2p client state":                "3933ae53fcf024445b3de4c12c5b5726e54f17d22ca95a8a342d5e2947d30768",
	"xp2p client subscription offers":  "6dc83b58063dba223368f3a2a58dd151e6553614ba8eff6fddf13bb9e64aecfa",
	"xp2p client subscription status":  "dfef75981003a4402ac8ab4d6b3bd6a08ea2bbdcf06626c4b519910d9f80510c",
	"xp2p heartbeat contract":          "f40c05e3d46a73d7e1445db6fedc953a65f8ee65af751ee730c4efe1dda81791",
	"xp2p nat-redirect list":           "c1525b68661c5747c8f87b329ee40be32470582decdba446fbf6390bfbfbae61",
	"xp2p nat-redirect add":            "037a73bcc983db1f4da658d47f6d31f6a62436e780efe29d2f5b2b775983a298",
	"xp2p nat-redirect remove":         "248a86ace022056d1f01ea1e168fe56781de7d19b5b67b490755bd2d9bb2697c",
	"xp2p server cert state":           "b904b839a9c65744f177b9309ed22242e2d3838006772fcbccbecadc2a2cc34b",
	"xp2p server cert set":             "1fc3ef023a71fe40f35720cd72449d02bcacc03d98af9d4e9ea6bd7671b3623b",
	"xp2p server dns-forward list":     "eceb3c3b97d9f583273e1ee90c3aa5bf465d51e2d764240e0d4812f35e21de97",
	"xp2p server dns-forward add":      "f68ac92f26771ad1f2898e7f8a6c036b29612664e7fd6a0e92e6357255a8a8dd",
	"xp2p server dns-forward remove":   "23ce757d574b35ea310cf8746a543dfe9ee447add1188f6d50f325e2f8051cb3",
	"xp2p server forward list":         "4fd65ede26026b6969155a4b2494d693fd0a5be944c5bf9fffe9f33689d6abaa",
	"xp2p server ha channel inspect":   "e56c3a310b20af8f92c3e50c1f7abe72d568dc06b815dbfa7fad30b07626ce68",
	"xp2p server ha channel list":      "5b422fb7d8da4f9925656b7bab185e04bef2064c30cdc687f5503fbb713fa962",
	"xp2p server ha group inspect":     "2435f2666a902fb1fd3d2ab8f04c793f723e4aad2528e6f61e6bb917e1f8abf9",
	"xp2p server ha member list":       "f52c9f52cefe22a57ce165f754cb74b7fcba98f699e120ed8802083e2530a7c9",
	"xp2p server ha peer list":         "644c43f5c60bd2841625dbba0d9e30f87b425fa7430824aebd29b922af1017b1",
	"xp2p server ha redirect list":     "33bdb7ba5228ba6b8d3a9435bfc8103564131722c6125c3e2ca5391254256d84",
	"xp2p server ha status":            "de5d265d7916a6c1fce4ba2b072ab1ebdcefcba9089af53233c3d63d054f0924",
	"xp2p server identity status":      "14f71f927cca2d0305c60f79bb460593b2eb528a20daeffd1dca8b46bd02a5a4",
	"xp2p server communication retire": "f0bf058be458d23c71fc2c79192632a50032115e772c3f17acdf14457e0bf843",
	"xp2p server communication set":    "537eea15b5f45d83e564e05843e79d5a2f97ded682d256545ef167f2d07be089",
	"xp2p server mode":                 "f936a121aa9ed3d4c0fa826851e22bff92b44f8d6f6c98cfd7ce5aab1ecbdfc1",
	"xp2p server profile":              "cb95bef14b537c85d46e7f63dd2ba4fd99e6fbe0e42fef259013b29e4b6937a7",
	"xp2p server redirect list":        "e378c5b5792a457fb1b538d4ed68bed1dda29303062b362b27bc1197b2f25ed8",
	"xp2p server reverse list":         "064d209a0401fd6b09d4f040b1e01c71d7273f5bcea8fa1ac3cc40a2260aba19",
	"xp2p server service status":       "155d8b63f684212917af1125eee87838ae7ebc25bf1de3f7b2b0281cf93b66f9",
	"xp2p server service restart":      "049fc6347339856c07ebc1bb7bd083f1fe269f9426c979b915d379d0ee3799aa",
	"xp2p server service start":        "80b72f81e8d2542b8500b18b5124ca5dfdb68ed5303be4f63c0026bcf15b2070",
	"xp2p server service stop":         "c72ccf5a8535490f17b3fab3d01bee590c899b681c8aa3eaa7eab5b326c8c518",
	"xp2p server remove":               "74c1282e184c6fd3c399701a1d51a0896646e6ff39d8eeb517a927890d6d56c8",
	"xp2p server state":                "f47f94d19c29a19d7adfa7280cd2741598faaa6f94060ba7e223f6171f3afa43",
	"xp2p server subscription disable": "862f9b5b6d9ba096760cb9fb4a67667087c6159608c86ba8ef322d11aae6a15d",
	"xp2p server subscription enable":  "972d5950132f8df95530f87beff77878883c5e877d93effb35633c987cce5064",
	"xp2p server subscription revoke":  "105e53fa4e5feb8e67de50d671531a904dcbed02482e1ab5de36f9b0a654c450",
	"xp2p server subscription rotate":  "d4a0e6c99247dbc762c97c963270852563835444bd5b956b8bbff0caedf3fd06",
	"xp2p server subscription show":    "af956a0a9b73dea4a8e03338e26cac3dd739a734c993221901f995c7c062a68d",
	"xp2p server user list":            "cfbd6a1f87a290f23641b4e937ab309ace9c29360958f7cc6dfcd051f484dc61",
}

var humanPlatformBaselineDigests = map[string]map[string]string{
	"xp2p client remove": {
		"linux": "b0fa810d1e3acf41a19a19e6ee7f334cbf9e5447ecdf496b9dbcadd268aa4bef",
	},
	"xp2p server cert set": {
		"linux": "519e91d7c9204cd7f9b399dcdc1754afe18f7a3c7bccbc0519f5dc5d60081702",
	},
	"xp2p server remove": {
		"linux": "3283020a8966ae68bbb1183c5434abdc1a72d333bcaf957a7c6ff2554bbb7162",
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
