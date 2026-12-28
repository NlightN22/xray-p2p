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
	"xp2p client forward list":         "7b0298903645dba2bfbd4fe28e549c6d4a8d79cfb00b332fc8c5d4ee87d98fdb",
	"xp2p client dns-forward list":     "34a55051a8b4431712044fd0b97f4bae65c3e5a086e99951bfd8e3a6d139fa18",
	"xp2p client dns-forward add":      "4c0d9454620d83d9f396049876de163e388aedf2493c09fa8d14283dcedf79e2",
	"xp2p client dns-forward remove":   "05df1d0e5eab23b1c8a776be68a95fc057ef53b8db0bf1cf0b7e3bee7f2c0dd7",
	"xp2p client group list":           "b8ab22c967f2b1133995874f16f67da9c46672612be85e2cbd300d1b899a7d02",
	"xp2p client connections":          "d7abbbd072e832ee7d33f03ee2d3da3c62e0badc965f4b8aa317d1a17239cde1",
	"xp2p client list":                 "dc02a999a0660ae6377d5cdbda8bc4e2aba866383cca0735109e4e459c19b91d",
	"xp2p client mode":                 "b914edf29d25f84f5442622813f29006484b71b0528f381f28384445f3bbf93a",
	"xp2p client remove":               "282726d2ec738a07c547b55d8cc9b868731131398b404c2b0ed66befb90ba2e9",
	"xp2p client obs":                  "b13ab9b4a55e5e63f513f37e5d1526eb9ade8705fab517a170dcdebd34a19657",
	"xp2p client redirect list":        "320c9e6c9bf6b3e7d14b4377be250cf84fbb69587f78eea0e30a277102613226",
	"xp2p client reverse list":         "04a5f0e447a1af84d91d6aed78f0f60f3a3c24006c314dfa3195e31eb5d704cc",
	"xp2p client service status":       "c63dc6593b267d065113cdd3e4ca7406845ad60d228b6e28edb2682e20f3e964",
	"xp2p client service restart":      "b6ae1c70569a07d84daa5a2c6f7ccfda9502e28cbecd2e35ced4882ddc762133",
	"xp2p client service start":        "268b767496a4f4f330edf8522c7403361d2527b6319754447db26ef8289a9fe5",
	"xp2p client service stop":         "63585ce2f0ad39a1a8f5e557e90b8a4f46074aba60fd46b9ab924a97bfa89fbd",
	"xp2p client state":                "46f90f174bb1ebcf9a1b7398e0b689e3eae3bc77992e730f289fd9715c41b9a0",
	"xp2p client subscription offers":  "e74f8dfb674dba5b0914e9c5d024fae8e63031aed2a7c68f3e6798f88eb2a7c3",
	"xp2p client subscription status":  "d85f68fef698dbb0de5854a04c263db4d89ab3829164e58f417606350b2363c9",
	"xp2p heartbeat contract":          "f40c05e3d46a73d7e1445db6fedc953a65f8ee65af751ee730c4efe1dda81791",
	"xp2p nat-redirect list":           "723bd0a3c116b12987f1ea2868bb134f4beae0851a7a88bf701307296030a6e2",
	"xp2p nat-redirect add":            "d2fc5510be709ad5922b5e3733a0db44445ff822c96482a7aa262bcd425198a6",
	"xp2p nat-redirect remove":         "8d48017e69386e6e23c5e79afa2c9b0935afdfe5c1838cd9f7648a9702d3c395",
	"xp2p server cert state":           "64999393049d7a01329eed7c4243d3547800f53c5f3b15049530a0e21b0993ab",
	"xp2p server cert set":             "70fee1637ee8bc48429c5bef0d968c5173874233a906eaa095c6615a5590594d",
	"xp2p server dns-forward list":     "34a55051a8b4431712044fd0b97f4bae65c3e5a086e99951bfd8e3a6d139fa18",
	"xp2p server dns-forward add":      "4c0d9454620d83d9f396049876de163e388aedf2493c09fa8d14283dcedf79e2",
	"xp2p server dns-forward remove":   "05df1d0e5eab23b1c8a776be68a95fc057ef53b8db0bf1cf0b7e3bee7f2c0dd7",
	"xp2p server forward list":         "7b0298903645dba2bfbd4fe28e549c6d4a8d79cfb00b332fc8c5d4ee87d98fdb",
	"xp2p server ha channel inspect":   "1b786f2142c71fb02dae3db86577df91cb3bd0166cd8915932f57e973312cc75",
	"xp2p server ha channel list":      "920be49d83366366ef9230089ae6f8f6f4f6c9425b33933f920f3782c3274dd0",
	"xp2p server ha group inspect":     "c531e13c63b730954b4afd3b96544157a2481f469e34b64923b0436f07a30fe6",
	"xp2p server ha member list":       "65dbb750094cce6d75dee368cdd6a95d505292409c68dc839a277735e395ffed",
	"xp2p server ha peer list":         "9f14c563be6ddb944260605330b0b62887f0e89b23bb3427df244121974c19eb",
	"xp2p server ha redirect list":     "b4d93002a11fa76b19f0d90e5279971ae7f58556ffb2b9aa55ccd3bb35a13efb",
	"xp2p server ha status":            "07c33ecbc27e99fdd70753f0b68fef9fb596138d356403c73029d6881dfb470b",
	"xp2p server identity status":      "79d3bd9bedd6801ae8172e203804e174e08d3a9533c97dad5b428e9725fbe6ae",
	"xp2p server communication retire": "d01403c6473177c282e13f9dbd24fa28a70d38d7e1ca820bb308c42274eb775b",
	"xp2p server communication set":    "660a14241d6c83a4a30ca658538ddca1bdecde519bec979d17b59ccc28af10ae",
	"xp2p server mode":                 "f589b3b87936f99cb1a5f6926d753ae0fd4635f1789d1a15bf964dff8023fd16",
	"xp2p server profile":              "84c542723476be078502b60961bcd250b3a7095ecafd4647aca945cb5e591e54",
	"xp2p server redirect list":        "320c9e6c9bf6b3e7d14b4377be250cf84fbb69587f78eea0e30a277102613226",
	"xp2p server reverse list":         "73de0e2aaac9a8df2dfc5fc6991a45446a5b24768d0fdd1b1ebb396eb39df2e4",
	"xp2p server service status":       "9d60c0b083642dad74c978f862f6ebe58c6a0be491cc16a6d7ccb2150a3d3b80",
	"xp2p server service restart":      "dae2ee14e248a5f05c5100365acaf5244b6bd140097e0e0a98e946536803d6ac",
	"xp2p server service start":        "6418114d588bb503aa67fbdd3abd490d1e4128475efa6a3823efe617b8d5cdfb",
	"xp2p server service stop":         "3bccd72cd6df325f92ef37a62cded5d9d9fd48acdbabedb4e6ab10633d47b38f",
	"xp2p server remove":               "ab0ad948cbf5b9a9137d75b717a9f82001aeb5dbafca80d432a71cefa456b27c",
	"xp2p server state":                "76a0adffd12ee94d2244d977143a1364af2376b7c46f9f7da0a7bd11b5eaac04",
	"xp2p server subscription disable": "4b350208ab658b811619a5941aabdf56db29512eebe11e06a6d6646c67adb10e",
	"xp2p server subscription enable":  "fcbd87b99268484fd17448e7455b42efb401dab4950d06b159717ce70dc69869",
	"xp2p server subscription revoke":  "5f8f7b08e1594e63c1e301fd312cda735a3cebb7d9b49d8b20bfe90e42a00b08",
	"xp2p server subscription rotate":  "12c1b4df0058f64ee7f92f68be75f61b7035b3fa6fb8d82f30140c9d153cf279",
	"xp2p server subscription show":    "821ef7bad08dd033b193b29b4c9e4d9c3e1715aed332ff6f8c5a23a8af0f5f68",
	"xp2p server user list":            "d60abde74f832c4c4046d380f4d965d6b81ab8053934f613fc7a148e8064be52",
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
