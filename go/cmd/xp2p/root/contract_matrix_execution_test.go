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
	"xp2p client forward list":        "6da4c3210d9e8687a2ba3fd3b6735726cd4578a45a423d6988c7af8351a34474",
	"xp2p client dns-forward list":    "ecf85b80d3dc4fbd4e270ea1bc22ae0512256dd3b86e337a5ce9d561755a501a",
	"xp2p client dns-forward add":     "a4e476ab0d851e2662069b6a34363bee767525458da646db29e89ee641ffb37a",
	"xp2p client dns-forward remove":  "bf7b6399f04bcdb9d663ebff78a2b68b32aef1d032c94ccee5b45ec5745cb49f",
	"xp2p client group list":          "ec5c9ac9f8fa08113cdf9105f9e4946277ed150619ca69625a657f6a8ad4fde1",
	"xp2p client list":                "91e8efa206655028581e9fd820001cd82f625fc2d13cc64a60f42144ae29fb83",
	"xp2p client mode":                "8635bbfcf98e0c88fc55a83ff41b9b06304585bbf83ba34a077158db1a50e3dd",
	"xp2p client remove":              "b7a1811e6fa1b7cf7c17b414b5adba44c5774c0a5b623f45a5c822bb9bd1fd59",
	"xp2p client obs":                 "8f17ca50b1e7224060368729c903ec1e6311717b5ae9f62dc664bb4b51014cbc",
	"xp2p client redirect list":       "2e29baf6fae81a19f62b45056f8151598eb5d09faa102100eaa6c7ff61a9c137",
	"xp2p client reverse list":        "5d862fda42c487266ed2397e3e839a9c09faba9f1ca15b300089991dfcacc4d5",
	"xp2p client service status":      "58ca39540c184947af8d460ca1ed46a8cc104972ad91481c062e66f06e758328",
	"xp2p client service restart":     "f930f8591662119e8f0e6a2ff03d46e9af0b80b180bb40af25eed7841baf7f5a",
	"xp2p client service start":       "ac22fddbd39b2332b51ef2eae872455e157ad21903985fdbd85c20864e824bed",
	"xp2p client service stop":        "49b0e6cc68e4578fdf0c4137643f179e2fe6baa6ccafe2f7e54e9bd814b2ed5b",
	"xp2p client state":               "901c3f68c1298edfa5926ec694eee426f87cbe567555192b610b532ec95b124d",
	"xp2p client subscription offers": "1e15cea53bd66e1ae03cc15ef78f51ae265384cad2019288ec8d17d3e03de1b0",
	"xp2p client subscription status": "d956cdc024a49f2ed848cc340afa579a9d2cce64943bca2c2af59aa339e54794",
	"xp2p heartbeat contract":         "f40c05e3d46a73d7e1445db6fedc953a65f8ee65af751ee730c4efe1dda81791",
	"xp2p nat-redirect list":          "b4c8280bc454af32e5df6a98de7279e2a6eeea762303e134a3f5bdd73dbd5346",
	"xp2p nat-redirect add":           "595f68118e92fb44b65a086f74d02e4efbbcb864e4526ecbf46c98ccc1381e16",
	"xp2p nat-redirect remove":        "283f5703c5502ae6c5c77b1b42d2feb931b359d458abab12fb436efa07a5839a",
	"xp2p server cert state":          "d263e908a7c2260012adf1d3e941e35b89ad52abf51f9e950d414e14e0fc3f2d",
	"xp2p server cert set":            "189ad1515d2a4c0514e8cc3d13e6bd6ebb080c5f77280c17677da849e8c95b95",
	"xp2p server dns-forward list":    "ecf85b80d3dc4fbd4e270ea1bc22ae0512256dd3b86e337a5ce9d561755a501a",
	"xp2p server dns-forward add":     "a4e476ab0d851e2662069b6a34363bee767525458da646db29e89ee641ffb37a",
	"xp2p server dns-forward remove":  "bf7b6399f04bcdb9d663ebff78a2b68b32aef1d032c94ccee5b45ec5745cb49f",
	"xp2p server forward list":        "6da4c3210d9e8687a2ba3fd3b6735726cd4578a45a423d6988c7af8351a34474",
	"xp2p server ha channel inspect":  "419ad12d5d527e4b0b2b093b0c314db6ad6799c9add75ffac5791441b37ecd81",
	"xp2p server ha channel list":     "77da4df2ce8b92207c751c047c382d6911a97f81fe0ca38659184488ed3ab14e",
	"xp2p server ha group inspect":    "e6b5f4720f1dd903c0975b64564b8fa63b00c7964631bf0389eecf71d9404392",
	"xp2p server ha member list":      "9b73126e2a5fa87be8c3888472c432cb7d46c6c385dcc4ab8b2933f998d06773",
	"xp2p server ha peer list":        "b708c36e54e60bce0e5534a9a0d156e4c27c970dc7efccb0a8212ccdc3b47fe6",
	"xp2p server ha redirect list":    "aa1858fdcf7e8f75c85f8a224c80ec5c5df92d33e94d54ef544e3e6c70241c82",
	"xp2p server ha status":           "798cfa8374646699ce107abbdddfa446f29ab67cb5827b9aaf822a296443d620",
	"xp2p server identity status":     "14b167f4588c96d72c6b82c4289205fb960d2041da371aaeecce25f152060830",
	"xp2p server mode":                "726d661d67f15cb0663e3e1327343bea13227153c2a642771a2fbdeaabaa84bd",
	"xp2p server profile":             "9ad4aac8bbdce4bf6b64fc696ac09cb2d13f70a6084f9a04cc74363b734c920c",
	"xp2p server redirect list":       "2e29baf6fae81a19f62b45056f8151598eb5d09faa102100eaa6c7ff61a9c137",
	"xp2p server reverse list":        "6cfd4c4d94df2305e1cefe7ede8018e9c3fb3c52c6ae07b6a303d642c9fc5881",
	"xp2p server service status":      "131b766d6ec489c5b4dd2fdab87b41ed5f49a827fcb63ca2a8fd7c5bdd64e666",
	"xp2p server service restart":     "65a4305e9d5d555a8f933bf1ae2c7e9d41bea62f72e8a7b1ee6c6dc0d1a6a2a1",
	"xp2p server service start":       "39e214f47369f1a8eb9fdcad130df620d46c3ec630a27b058ea44469bac17f23",
	"xp2p server service stop":        "08e1dfecd0769f29f2eda98709cb2844a429be8e4c12a0d7c39d65a848d60ff4",
	"xp2p server remove":              "bf700cb8357864e34a51303629841cdca3ba203c62e8a332f7acd974b3b9c666",
	"xp2p server state":               "958514108e2911690760488a18b3945cc62daf1d2744994c9ff0f717df0681ac",
	"xp2p server user list":           "b3d20d6fc6c84ede02e29af10c2bc45d3c8c33e507b98ffb1bdf4dd811f471a6",
}

var humanPlatformBaselineDigests = map[string]map[string]string{
	"xp2p client remove": {
		"linux": "c3ab73fb535979d6f40d6ac2636d110b36a87d4ccb93421ea919effa9c3b75f5",
	},
	"xp2p server cert set": {
		"linux": "d43e06bf2f6333a8495f790ee193949b3f9eea4c46541562b304cce5901d1179",
	},
	"xp2p server remove": {
		"linux": "ef77bf6a62e4904afbc68965d4715ac9934d0efd1e51bf768304a11777bd075b",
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
