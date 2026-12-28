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
	"xp2p client forward list":         "14377b83f9493d20b33b77eef35163a36c5c742fe2684cc79c6572ccb9d407de",
	"xp2p client dns-forward list":     "6b9c5bce0d9bac73a46c6b5712704e831195edb5ad2a1f45e7f085756e429209",
	"xp2p client dns-forward add":      "619fe5f1f1509689d1751dc4bbfac12242baaf4c44697a20a93bf0f8a2573756",
	"xp2p client dns-forward remove":   "5e9a006577f83840559569945946f22caafecbfc1fecbebfe52df872635c9e92",
	"xp2p client group list":           "089bfc3109ef1b095239799f6d5dc8f1ff06b1877baeb6eb9c60122bfe5d6787",
	"xp2p client connections":          "32e54d1025d2393ecb3686020b0ffb78d90f2bdd6acf04f2da26aba4695c2ef1",
	"xp2p client list":                 "5baee4f53b08251555a6b23f58c4b77ef4093b01f5335be9307af1454e51b473",
	"xp2p client mode":                 "6b038f178e1d074ebaa8dd60561d8429b40fcd02274c1d51b5388e42199c304b",
	"xp2p client remove":               "cc3f95ddfde4c447534aed18d2c2bf49801753cf4725adb0f0888b46f527aebc",
	"xp2p client obs":                  "a35f21c29943dd773fbffda449320edf12a0da493064cfe63d46528cfae42b29",
	"xp2p client redirect list":        "7f994593e9d01f64ed691c5dc41b2be35ced13beba9a9fcade716f5a80f3c900",
	"xp2p client reverse list":         "f463b6b5d32fef3c24938fbb46d17edc4e0a65b11f04bf761740269174c68f98",
	"xp2p client service status":       "c35c725e84c5b22ee76c5fde8661d803bc54e55a6c0c04817107c77f20b1151b",
	"xp2p client service restart":      "c17fbb04ee01a74cca9ad9f2d201e0d81d6aefaedfad4474444e72fe2ab685dc",
	"xp2p client service start":        "b025d14756ea53d229f1a04225fb18db61df57acc7a858aa81ffd6405b4d6c35",
	"xp2p client service stop":         "14312012822534722e046957e9dd893317526ff4585c30e8112c6ed15f7ec887",
	"xp2p client state":                "cdb4792db16c8bc9228e00568341d6a5ea0ca8c70837cefbdea57c86f171b358",
	"xp2p client subscription offers":  "adbb3e3cd5098e0349afead4bf0a93bdee77d2c2345a00d5197be2de31fab095",
	"xp2p client subscription status":  "f5963503b16a550a3e34b38a4da4d4562d330f58f23add7c0eaf01801ab6e363",
	"xp2p heartbeat contract":          "f40c05e3d46a73d7e1445db6fedc953a65f8ee65af751ee730c4efe1dda81791",
	"xp2p nat-redirect list":           "5b84bbf4e301b6efb4e84a6ea6d4271efa85206a198684d0e68fd6da8e80727a",
	"xp2p nat-redirect add":            "1296f67ace2459936c9b25f4e274cde6c38c86f56a270015d5d1b8d32d0993a5",
	"xp2p nat-redirect remove":         "1f969916485581cd273fdc2cbff6162ddfcb24373598d400403ec571496dce9c",
	"xp2p server cert state":           "cd27900be8a8051383accee57e6cb56985b020d6de4e7b5b6173352a438fb98d",
	"xp2p server cert set":             "7dfaed004c1aaa7707324460bb85daba0e221f59f08e0dd4a63e66082f1396a2",
	"xp2p server dns-forward list":     "6b9c5bce0d9bac73a46c6b5712704e831195edb5ad2a1f45e7f085756e429209",
	"xp2p server dns-forward add":      "619fe5f1f1509689d1751dc4bbfac12242baaf4c44697a20a93bf0f8a2573756",
	"xp2p server dns-forward remove":   "5e9a006577f83840559569945946f22caafecbfc1fecbebfe52df872635c9e92",
	"xp2p server forward list":         "14377b83f9493d20b33b77eef35163a36c5c742fe2684cc79c6572ccb9d407de",
	"xp2p server ha channel inspect":   "6e5a07ddb1fe90c27b642fa2a81c6f810454e018566abb3c0972d827574f39e5",
	"xp2p server ha channel list":      "f914af2ba8ae4bca7eadbff224ef21e37a63b972b40c83fec4b417faeca0a14c",
	"xp2p server ha group inspect":     "9f47a1f8a1691ff8df4aea2e35ddc8321f302e862e6c7822d9f0f585fd2edd05",
	"xp2p server ha member list":       "6e546b788a6cc0b24f32bf278253f4b8570badb8503f875f50f4eda46db2d18e",
	"xp2p server ha peer list":         "1e4bce7c813a2188d2946ef6167f6da52569207d34836b09b2730ba8c7c55631",
	"xp2p server ha redirect list":     "e695c3ad8958395a79f714cc5e4a5a0c68bbefd36ca9d1cf2263d07cfaba4d13",
	"xp2p server ha status":            "35632cebf3ebfb3e5c66ede32d0824cd66467f8a93457d24b93ae39b9f13e2ec",
	"xp2p server identity status":      "874d59c1ef04220901fd5e74708d2da82127e0c18b40810510c229295c002b3e",
	"xp2p server communication retire": "77da39b968978e0f6a8b7b0e40946d07b300dab57c1a3e77c189ed179a57f84b",
	"xp2p server communication set":    "c44dbd63c614c2b6fc69150d8bd9609247f4d5eb422793d846f487337218f6a1",
	"xp2p server mode":                 "96110a7cc7c42e997e2f96ad5ef996b3f2ae6282af74f0c7856baf04959eaeed",
	"xp2p server profile":              "6c123ec001c6b2d5e24b9711f2caf780c29fdcfa541068cd076cdd22472444f6",
	"xp2p server redirect list":        "7f994593e9d01f64ed691c5dc41b2be35ced13beba9a9fcade716f5a80f3c900",
	"xp2p server reverse list":         "4a1a1b6d119689b8d322bc532d605b108ac6e1e80a19ab19359800c176c1e323",
	"xp2p server service status":       "2628e3c6a25c9fcea4ba25605094b986a1e79702098b508a7925da98085dcfce",
	"xp2p server service restart":      "627fa4789fdc22ee7fea573bbffeac4c5793b397776600f97dcf94ed57e5633e",
	"xp2p server service start":        "5492365846d2f76904f94cbe351f90bc5c83396e2bc223bf3d59dde129f7cbf2",
	"xp2p server service stop":         "a3c0159b45aa06e266716ec6d7cf45430fd5068f2e1d66b3fe2681c543042268",
	"xp2p server remove":               "df7bf938fa08a3dcfeae67cfe977916049d74889c6fc30fb8f42545b15a148fd",
	"xp2p server state":                "86623b146e716dd8dbcd322483694f5e8a07605dd9a2b063ed46fb49700b14e7",
	"xp2p server subscription disable": "653224b9aa418c1f985fb9d2919aff1a5f7eb3aa5309fb10f52e272d2f9d5dfc",
	"xp2p server subscription enable":  "997eb04badc3b27c080d1fddebbbe004b005cbf71eb8cf82dadb1df5f6cf8b1b",
	"xp2p server subscription revoke":  "624ee38cb3248c930b14175309d9d5561b64069f9249c7fc12d03d3fbe066071",
	"xp2p server subscription rotate":  "bfb7059660ac80d4aeb5350f6d7120e64834a986e22be8f3637c2198d2062039",
	"xp2p server subscription show":    "b9835823393438b0933a56a54e71b73bb4653b174ec7d43e935d4115315a946a",
	"xp2p server user list":            "05c4eedee45985b82cc299000449c956cc8abc66df6d9d896bb95d5683ef0135",
}

var humanPlatformBaselineDigests = map[string]map[string]string{
	"xp2p client remove": {
		"linux": "4a592191fc9de70e6b2b5721816e98f1f1d8a484097f7084ae7fab88fa022b6c",
	},
	"xp2p server cert set": {
		"linux": "14bad13ab35de96b8a29b807b40218f31f7068cb7e3f633cd396fa1a302ccfc6",
	},
	"xp2p server remove": {
		"linux": "380aa76de290c602e66989998c701b4b79c1e3f55bcd6eea54cfd467a535f6c5",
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
