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
	"xp2p client forward list":        "0c1edeaab7132df2869d2e12ca99fcdca7ce86502c658de8f350d7cba556949e",
	"xp2p client dns-forward list":    "c585370a828133c4e216bfdf06c8285836e70c542633c42cf31aaac0c17bd525",
	"xp2p client dns-forward add":     "84392780c8ca53ef43321696a6c977e38a248537cc8287c5eb259b9efb07c60d",
	"xp2p client dns-forward remove":  "186ed69068bea130ad182dc8199200de5ad479329a55d635b90a437023f56de8",
	"xp2p client group list":          "eabc9bebf80322ebba0e1bb8383e5471dff1698895eee4a2d599972ff15b2877",
	"xp2p client connections":         "d20c99320b0ce5d3f9fbcc47a0eb145b23a61c65f7a345435d01c98a9c5138dd",
	"xp2p client list":                "02bb7145fd5565af07dc43930778fbe758e87e15a71e7c8524bffd6394a643fa",
	"xp2p client mode":                "c7edde9d57926b0b21dc28b2da128bdf6e42ce9544745daf2c045a5a65f83fe9",
	"xp2p client remove":              "50e48937673abd7e0adc9c55b103c47029d9ae4b858164e68e2ee1f5047f8671",
	"xp2p client obs":                 "51b146df0ae8303b0933c4a64415a82d1f288f0e751f83f6bddce169b3e559e0",
	"xp2p client redirect list":       "8436b4f0c28dff215635552fa3ecb3153dc8fa1cd9bc6bd707a7e6293c7bf407",
	"xp2p client reverse list":        "0e0bcf96334d6112d3b692c91fac0e0c4361a275b49972ba34697c85c5691e18",
	"xp2p client service status":      "2233cffe07421cb57a63ca655dc2f7b1c327b41a418abfd6be6c117207a455e7",
	"xp2p client service restart":     "44983aab307f176f2d8467867546fc1bacf214fe1105336b90b7a1974a55d672",
	"xp2p client service start":       "aac9dbbedcde9928ab2fea3dd463dea1f034316e95dbde2fd1681eb3a3e0eb15",
	"xp2p client service stop":        "1f84ed98c88033832fb22a7d2f85af45d1edfe40e6175f06baffeeb3b06636eb",
	"xp2p client state":               "479e796e5f8d90e3532cb9889aa0b5871643b81021bc480ae4e5b304ba8bf34b",
	"xp2p client subscription offers": "a6c2b66354648a2519d7f9746dc0228485aeda477e6010a5c0f797bac8d31c60",
	"xp2p client subscription status": "eb944ca9891c912f49e8a1e42b41a4a20efd225e57aa0f052095efe31383d039",
	"xp2p heartbeat contract":         "f40c05e3d46a73d7e1445db6fedc953a65f8ee65af751ee730c4efe1dda81791",
	"xp2p nat-redirect list":          "85234b85e943517175f34ca382d543f1634973155226f9c5023fce3361fbee5d",
	"xp2p nat-redirect add":           "51b1c596a5f1f81297b5a90422070b141ca11a02116e7c27f9b9acc00bed5dba",
	"xp2p nat-redirect remove":        "f96e72e8c86cfea3cc01f3d2db62dca911524dd273efea0718a9e3c43bf3c345",
	"xp2p server cert state":          "e7d9ab5c1fa95316cbe6b8805607dc0a13828c5ed460a741875386fbd64b6a7b",
	"xp2p server cert set":            "31f7dfb70d23a0648166cbf70baf3cc242b34f0a0d37cac954b6670e34d6696f",
	"xp2p server dns-forward list":    "c585370a828133c4e216bfdf06c8285836e70c542633c42cf31aaac0c17bd525",
	"xp2p server dns-forward add":     "84392780c8ca53ef43321696a6c977e38a248537cc8287c5eb259b9efb07c60d",
	"xp2p server dns-forward remove":  "186ed69068bea130ad182dc8199200de5ad479329a55d635b90a437023f56de8",
	"xp2p server forward list":        "0c1edeaab7132df2869d2e12ca99fcdca7ce86502c658de8f350d7cba556949e",
	"xp2p server ha channel inspect":  "9a5d6b37417398dc94c351c5d9308856db624a500698e2c40b4de7d5f88e4582",
	"xp2p server ha channel list":     "c39d468dacfa20dd90274265607fa5496c66db436347efc909c6ba5efbabd93e",
	"xp2p server ha group inspect":    "6ac4c63be96929c88563c923309fee0a35ee06d8bb781612b2da90fca119c0a2",
	"xp2p server ha member list":      "f5356e50f9e7c0d6a7cb009a02d25bf56e07908e8aee963aecf15780eaf91d05",
	"xp2p server ha peer list":        "63655d23ec1173b643210c3a0476c26de1d777415f23e77feee1185dffcceb60",
	"xp2p server ha redirect list":    "93b61d8bfe93b88e3b68c4957a4380e0573c91a39aff5e6da0ff73f3bb73f3b5",
	"xp2p server ha status":           "a9b2fb4d6e4de80ee4807d645c900de3f46e9ff48627ffbfbd779961218e4b58",
	"xp2p server identity status":     "0391215b74320f830537fa1740e865109b5fdce4e7059b3a16a0d25246d5199c",
	"xp2p server mode":                "2479b2873eb204c4a539e77e93cb27dc89821e4b2d9688a7ed94203e78c9993e",
	"xp2p server profile":             "5b34f61893095bea8d8e53a76fe7394d6128e211ffd5f7d760a651fab5fdd426",
	"xp2p server redirect list":       "8436b4f0c28dff215635552fa3ecb3153dc8fa1cd9bc6bd707a7e6293c7bf407",
	"xp2p server reverse list":        "24f0f1dc7ef766552414ba95785300b331cbac6c6aba35adf49171b73aa93a62",
	"xp2p server service status":      "5d92d671b68d1d818fd5fc5dfc2759804bee7ee782667d3af1c345b6a0895908",
	"xp2p server service restart":     "3a7110eebda4c0e24dc7cb31b73d8fbc67c567aaa9a458a8ff8c8c80b94f8aaf",
	"xp2p server service start":       "7e19eb5eb3021554044d202ddd6232de18344152be2d80960b8520df9a64add2",
	"xp2p server service stop":        "18f716335b08f738099df2411bc5d71aedd161fcc252a7eede97e5e108857f7d",
	"xp2p server remove":              "ea0356fef91c16c004a49c0d118655ca4f8cfa259ad1bcc5e34a188d8acd04e9",
	"xp2p server state":               "75db3a884705840dc34950d1ce779377014199647a363388abf30b939638c527",
	"xp2p server user list":           "e5df3c36904d4f2ebf4400976d6466c46a6d44ee631e790530a1eff7ceca475a",
}

var humanPlatformBaselineDigests = map[string]map[string]string{
	"xp2p client remove": {
		"linux": "2fe468f064eb6f595bd3d2a85cb0debdf4e25d15cb5972f77070f094039777bf",
	},
	"xp2p server cert set": {
		"linux": "2d7d52ee38ca6f4ca1d9ef8933dd32843b8f2abe26d89301fd8bca024e906384",
	},
	"xp2p server remove": {
		"linux": "2383a79f6bd33d6844ecb1abfacbc7511776638183cba4635614e9ee97136433",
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
