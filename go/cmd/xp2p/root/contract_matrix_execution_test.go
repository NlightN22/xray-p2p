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
	"xp2p client forward list":         "c935a23c0e14c16472eac617a892b80fe29069da8c189f1d931abb0a02fa37ee",
	"xp2p client dns-forward list":     "cf85dd379894f98c8ad62d0c4cf50f1d12bd74f141eac83dbb735f7fe126e45c",
	"xp2p client dns-forward add":      "cd6078aaf4616a9ed9a95ab330c7d9bf9196018465d1a7d7e2eed6657ec3ff70",
	"xp2p client dns-forward remove":   "c010d888c60e3098ee6b856c00e18a542e9f31620991575cc9e219b871df3dc6",
	"xp2p client group list":           "bb812f26ce117f4a3a415ed0188a8e92fd655ac3ccd62e844808e5b499a0fc32",
	"xp2p client connections":          "fa48a6311e1d08be81de86642d33f53e0a7f675d50f7904ade4222eb25908c30",
	"xp2p client list":                 "01cf53215f6d37467b078640d2c9a0a077511b02634844a2370084649913f233",
	"xp2p client mode":                 "f388b4491c00df027c19f9e888d2cfd8c011b2820f767de22d6f1e3ef96c62f4",
	"xp2p client remove":               "26455a3a6541c34ab4d4a64efc57377629913453a4a7f8b1aa57cde06f7075be",
	"xp2p client obs":                  "6e1fc4ca9eb53d68e7f8e8cf375ab378cb9b6608e21fa5abf72a2b9c1da5ab26",
	"xp2p client redirect list":        "bcaeec12fe96084e6a3d2c28886953f0025d5d1c28c407594399fc563c45322d",
	"xp2p client reverse list":         "40e6ac9cd4f54daa9997307f670f8da1c9be79b5e559f59290636905f933ae10",
	"xp2p client service status":       "7190ec2160b49cb84190d479f3d94e325de655cea502cbaa6de66567d49c033a",
	"xp2p client service restart":      "b2121ceeb04b5fe5449a62fa2c3f217de331ccc90f34612f0ab4dad4f694243e",
	"xp2p client service start":        "46c18402719bcde2505d9378050b3a824686c9c54d9dd6e6b7c20c126f0ef8d3",
	"xp2p client service stop":         "152370ee01f9cb84d8b0a46c8d07262cad1fe868b83d205767c9df263a3c0ff9",
	"xp2p client state":                "c7000df0bb5587d9e3e19ed273b0d86d2380d059de42f955745048d1e5a8a578",
	"xp2p client subscription offers":  "fd00ca292b60404d24b6317d3145b91b98c6bcd9d7579cd710a3d1e866f8d573",
	"xp2p client subscription status":  "6d7448dbb34573472e0a0744045475cacb7c9075e77e4434799c466ed3044095",
	"xp2p heartbeat contract":          "f40c05e3d46a73d7e1445db6fedc953a65f8ee65af751ee730c4efe1dda81791",
	"xp2p nat-redirect list":           "3720fb56d2e7dd709c6a15818fb0a223ef01a14afcb648f99c78f4f6038c6126",
	"xp2p nat-redirect add":            "05be6cad2e18baa25941cdf2d142e915316e620249a61869979d9ef70049b3f5",
	"xp2p nat-redirect remove":         "f5fb9cd9c006462ea23f1ad6e1fe67e590db7592242ebd7a26b612ed3f0ed11d",
	"xp2p server cert state":           "c3205d5333f277c2db00b958d375d17658aa1da74c37dce6a71bfd76dd9a0e92",
	"xp2p server cert set":             "d6960f8cd6913617d12d1cb47da2a217e7988e12731218ed4df13e627ab9069e",
	"xp2p server dns-forward list":     "cf85dd379894f98c8ad62d0c4cf50f1d12bd74f141eac83dbb735f7fe126e45c",
	"xp2p server dns-forward add":      "cd6078aaf4616a9ed9a95ab330c7d9bf9196018465d1a7d7e2eed6657ec3ff70",
	"xp2p server dns-forward remove":   "c010d888c60e3098ee6b856c00e18a542e9f31620991575cc9e219b871df3dc6",
	"xp2p server forward list":         "c935a23c0e14c16472eac617a892b80fe29069da8c189f1d931abb0a02fa37ee",
	"xp2p server ha channel inspect":   "14484c7d470b925ebc34c9df892f3e36363eb644903583e9cbd95f4fce3b190b",
	"xp2p server ha channel list":      "e566bc27d119c0c8d679d2324656cabd7c5988e06c7df9bacbae59620ae925b1",
	"xp2p server ha group inspect":     "9566cd756f2a17cb062dab49f218186396af2543cb68e38ded61186982c362ee",
	"xp2p server ha member list":       "1bc806fbe3b0c2c48b19d0ddd3a379de282c27ff62d9a304bf51f2bb8b291812",
	"xp2p server ha peer list":         "01164b4458c40102f7b06501f1d54006e096ff973393aa4701e3c36905fd163e",
	"xp2p server ha redirect list":     "fd17fee68626a2948aab9a63b06f78866b48579ae245e4add0de813c69c8b0b1",
	"xp2p server ha status":            "bf7a2b53b5856221b1f788185f909c0421369ed4c28aeb8645eccff6f910d6eb",
	"xp2p server identity status":      "3bc8daf8e2cd67ea7271759493b38d8049e741d8f759c5c268fea8ede7a833d2",
	"xp2p server communication retire": "532bf20e8462d3d5afebb6c25c0e8dd7aa72e5bc82386e464e5cfe70a85cea27",
	"xp2p server communication set":    "36a1c6245660666d6509fcdd2a4cf6ba36b192897a041e3c1242ad8eb600a8cd",
	"xp2p server mode":                 "9aba46de138dcfacb9d9b15c2f603ab731720554e6af7b15076661d7e53f90c5",
	"xp2p server profile":              "e560dc369092c98916f1d7aa58a06fca2853ae3d38d1a56316b5650b2f5ad95e",
	"xp2p server redirect list":        "bcaeec12fe96084e6a3d2c28886953f0025d5d1c28c407594399fc563c45322d",
	"xp2p server reverse list":         "1047f2eb8a989cf2add34f0a1d90a037b1f167027b57437458021afe6ee087bc",
	"xp2p server service status":       "4d96151f763801c4a0c3c5195e48fead444106a97214b43ec20e8853fb3e7383",
	"xp2p server service restart":      "d104655d3c90ec2de9c9f5aeb0b5124fb981a96b270867659c7fade2f9e90a3c",
	"xp2p server service start":        "82b9b70a5a5eadff8ac3ebddaa50cf696abb37453da6ab47754376c84d9e6d12",
	"xp2p server service stop":         "65dda3709ef8b688a9de4364f46d07f063779670adce9197fe2ce9cfdc834887",
	"xp2p server remove":               "26976750e757c90acb6fbdbfb990b3c6a152e9fb2273ddc28dec8c92a77d0cfd",
	"xp2p server state":                "8a94744241d2dd7fb1f9e2891eb5cbb4c8cd65b4e8e1b0465689391f1f739037",
	"xp2p server subscription disable": "7fc9be3af35cf716653b1db3b9b11b001a7fbaf22eb34306d3c96338b69f1482",
	"xp2p server subscription enable":  "5901b51f77bee0aae56e9cc0b3027149b0c3df099a4ee4e408963ec9841001f8",
	"xp2p server subscription revoke":  "d3fd4e8d54b6ada8ea366ab5ec29f4dacabb8cf19a04cfdb5e427eec46155baf",
	"xp2p server subscription rotate":  "5e40a3690984f6507e71eccdedc83bf684f6e0e121a65052551aeea5de755cea",
	"xp2p server subscription show":    "6cea11b62c4a83b4420691506f88886cd8fa591c4c278ecf6fb28a4c5b7cfeff",
	"xp2p server user list":            "a12baa1b8eaa820f4c052232f44324a0718fb3b3545d2d9ddcb73bcf783cede6",
}

var humanPlatformBaselineDigests = map[string]map[string]string{
	"xp2p client remove": {
		"linux": "7056e6910f4bd6e7eb0ae3862b29198c21b60e52557c0f907d1bc62cf931a254",
	},
	"xp2p server cert set": {
		"linux": "e2b0215056846f6272d4f1923bc2e6881cb0a28c9f1645abeef38ba5adf69791",
	},
	"xp2p server remove": {
		"linux": "ef4f505cb13c197359ac6e34dd3d2ee69f04030a99576c18e05218ca4b6b0598",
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
