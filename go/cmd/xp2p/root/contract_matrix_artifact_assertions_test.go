package root

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"regexp"
	"sort"
	"strings"
	"testing"

	clioutput "github.com/NlightN22/xray-p2p/go/internal/cli/output"
)

func assertStage4ArchiveSuccess(t *testing.T, command string, args []string, path string) {
	t.Helper()
	result := assertStage4Success(t, command, executeContractCase(args, false))
	if result["path"] != path {
		t.Fatalf("artifact path: got %#v want %q", result["path"], path)
	}
	info, err := os.Stat(path)
	if err != nil || info.Size() == 0 {
		t.Fatalf("artifact was not created: info=%v err=%v", info, err)
	}
	reader, err := zip.OpenReader(path)
	if err != nil {
		t.Fatalf("artifact is not a valid zip: %v", err)
	}
	_ = reader.Close()
}

func assertStage4ArchiveMetadata(t *testing.T, path string, marker []byte) {
	t.Helper()
	reader, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	for _, file := range reader.File {
		stream, openErr := file.Open()
		if openErr != nil {
			t.Fatal(openErr)
		}
		content, readErr := io.ReadAll(stream)
		_ = stream.Close()
		if readErr != nil {
			t.Fatal(readErr)
		}
		if bytes.Contains(content, marker) {
			return
		}
	}
	t.Fatalf("archive %s does not retain Unicode/control metadata %q", path, marker)
}

func assertStage4Success(t *testing.T, command string, execution contractExecution) map[string]any {
	t.Helper()
	if execution.exitCode != 0 || execution.err != nil || execution.stderr != "" {
		t.Fatalf("exit=%d err=%v stdout=%q stderr=%q", execution.exitCode, execution.err, execution.stdout, execution.stderr)
	}
	document := assertJSONDocument(t, execution.stdout)
	var envelope struct {
		SchemaVersion string         `json:"schema_version"`
		Command       string         `json:"command"`
		Result        map[string]any `json:"result"`
	}
	if err := json.Unmarshal(document, &envelope); err != nil {
		t.Fatal(err)
	}
	if envelope.SchemaVersion != clioutput.SchemaVersion || envelope.Command != command {
		t.Fatalf("unexpected envelope: %#v", envelope)
	}
	assertExactStage4ResultSchema(t, command, envelope.Result)
	if strings.Contains(execution.stdout, "\x1b[") {
		t.Fatalf("ANSI leaked to JSON output: %q", execution.stdout)
	}
	return envelope.Result
}

type stage4SchemaField struct {
	kind   string
	nested map[string]stage4SchemaField
}

var stage4ResultSchemas = map[string]map[string]stage4SchemaField{
	"xp2p client debug bundle": {"path": {kind: "string"}},
	"xp2p client deploy": {
		"status": {kind: "string"}, "link": {kind: "string"},
		"install_dir": {kind: "string"}, "config_dir": {kind: "string"},
		"tun_enabled": {kind: "bool"}, "tun_mode": {kind: "string"},
		"service_active": {kind: "bool"},
	},
	"xp2p client export": {"path": {kind: "string"}},
	"xp2p client import": {
		"status": {kind: "string"}, "path": {kind: "string"},
	},
	"xp2p client install": {
		"status": {kind: "string"}, "install_dir": {kind: "string"},
		"config_dir": {kind: "string"}, "host": {kind: "string"},
		"port": {kind: "string"}, "user": {kind: "string"},
	},
	"xp2p server debug bundle": {"path": {kind: "string"}},
	"xp2p server export":       {"path": {kind: "string"}},
	"xp2p server identity provision": {
		"user_id": {kind: "string"}, "link": {kind: "string"},
	},
	"xp2p server import": {
		"status": {kind: "string"}, "path": {kind: "string"},
	},
	"xp2p server install": {
		"status": {kind: "string"}, "install_dir": {kind: "string"},
		"config_dir": {kind: "string"},
		"credential": {
			kind: "object",
			nested: map[string]stage4SchemaField{
				"user": {kind: "string"}, "password": {kind: "string"},
				"link": {kind: "string"},
			},
		},
		"warnings": {kind: "array"},
	},
	"xp2p server user add": {
		"user_id": {kind: "string"}, "password": {kind: "string"},
		"link": {kind: "string"}, "warnings": {kind: "array"},
	},
	"xp2p server user rotate": {
		"credential": {kind: "string"}, "generation": {kind: "number"},
		"previous_valid_until": {kind: "string"}, "user_id": {kind: "string"},
	},
}

func assertExactStage4ResultSchema(t *testing.T, command string, result map[string]any) {
	t.Helper()
	schema, ok := stage4ResultSchemas[command]
	if !ok {
		t.Fatalf("missing exact result schema for %s", command)
	}
	assertStage4ObjectSchema(t, "result", result, schema)
}

func assertStage4ObjectSchema(
	t *testing.T,
	path string,
	value map[string]any,
	schema map[string]stage4SchemaField,
) {
	t.Helper()
	if len(value) != len(schema) {
		t.Fatalf("%s keys changed: got=%v want=%v", path, sortedStage4Keys(value), sortedStage4SchemaKeys(schema))
	}
	for key, field := range schema {
		child, ok := value[key]
		if !ok {
			t.Fatalf("%s.%s is missing", path, key)
		}
		switch field.kind {
		case "string":
			if _, ok := child.(string); !ok {
				t.Fatalf("%s.%s type changed: %T", path, key, child)
			}
		case "bool":
			if _, ok := child.(bool); !ok {
				t.Fatalf("%s.%s type changed: %T", path, key, child)
			}
		case "number":
			if _, ok := child.(float64); !ok {
				t.Fatalf("%s.%s type changed: %T", path, key, child)
			}
		case "array":
			if _, ok := child.([]any); !ok {
				t.Fatalf("%s.%s type changed: %T", path, key, child)
			}
		case "object":
			object, ok := child.(map[string]any)
			if !ok {
				t.Fatalf("%s.%s type changed: %T", path, key, child)
			}
			assertStage4ObjectSchema(t, path+"."+key, object, field.nested)
		default:
			t.Fatalf("unsupported schema kind %q for %s.%s", field.kind, path, key)
		}
	}
}

func sortedStage4Keys(value map[string]any) []string {
	keys := make([]string, 0, len(value))
	for key := range value {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func sortedStage4SchemaKeys(value map[string]stage4SchemaField) []string {
	keys := make([]string, 0, len(value))
	for key := range value {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func assertStage4Failure(t *testing.T, command string, execution contractExecution, secrets ...string) {
	t.Helper()
	if execution.exitCode == 0 || execution.err == nil || execution.stdout != "" {
		t.Fatalf("invalid failure framing: exit=%d err=%v stdout=%q", execution.exitCode, execution.err, execution.stdout)
	}
	document := assertJSONDocument(t, execution.stderr)
	var envelope clioutput.ErrorEnvelope
	if err := json.Unmarshal(document, &envelope); err != nil {
		t.Fatal(err)
	}
	if envelope.Command != command || envelope.Error.Code != "command_failed" {
		t.Fatalf("unexpected error envelope: %#v", envelope)
	}
	for _, secret := range secrets {
		if strings.Contains(execution.stderr, secret) {
			t.Fatalf("failure leaked secret %q: %q", secret, execution.stderr)
		}
	}
	if strings.Contains(execution.stderr, "\x1b[") {
		t.Fatalf("ANSI leaked to stderr: %q", execution.stderr)
	}
}

var (
	stage4UUIDPattern          = regexp.MustCompile(`(?i)\b[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\b`)
	stage4TimePattern          = regexp.MustCompile(`\b\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d+)?Z\b`)
	stage4LinkPattern          = regexp.MustCompile(`(?i)\b(?:trojan|vless)://\S+`)
	stage4GeneratedUserPattern = regexp.MustCompile(`\bclient-[a-z0-9]+@xp2p\.local\b`)
)

var stage4HumanBaselineDigests = map[string]string{
	"xp2p client debug bundle":       "9cc8ce3137bc620ef8ea754afd4aa10863b4bfe53b1b27514388de02690a1c34",
	"xp2p client deploy":             "07f8add87ec92274441d6e7e8fda1d8f235c9b7731d8878fed16370c2e59c086",
	"xp2p client export":             "40f6e31fb67f43dc7e4bfc1241494b42fce9fe690979010be6632f9d2e315b05",
	"xp2p client import":             "6dadeea2d8c92ffd7696573809bf54399aa96f625fa795613b76ab83c334b05f",
	"xp2p client install":            "78d92be2c168a3ea770a6119d45c9652cb26a5bb364fbdae87ee98eed3f42ee6",
	"xp2p server debug bundle":       "76eaf11df11b30ab0f934520e1ed79e0044c6be432113623e26f315498669374",
	"xp2p server export":             "481541aefeb5e61b6a6282b7a0a36878eec5382c010cccbd59e4eaf33b384e06",
	"xp2p server identity provision": "2270e4233c0f21a300591ab2644693186ed80a95459e7398b06790395c45c992",
	"xp2p server import":             "6899bf85d704dcb14cb3729bbecc6a930b7f9d081d6d9942b04c9e2267b6b11c",
	"xp2p server install":            "f19c62fe560cc76a4f93bb9aebd8e18410a25dc221e685f1fe705dae59ee0e04",
	"xp2p server user add":           "cc4c36d5344234815044ef2ea77d7cb02de937b93cff520be592aa8301fc209f",
	"xp2p server user rotate":        "47cb839eaaa9d3329226b5bfb308de6b2e2655fe0d2e4c61bc33a61e39f83045",
}

func assertStage4Human(
	t *testing.T,
	command, stdout, stderr string,
	err error,
	expected ...string,
) {
	t.Helper()
	if err != nil {
		t.Fatalf("human execution failed: %v stdout=%q stderr=%q", err, stdout, stderr)
	}
	raw := stdout + stderr
	if strings.Contains(raw, "\x1b[") {
		t.Fatalf("human output contains ANSI: %q", raw)
	}
	for _, value := range expected {
		if !strings.Contains(raw, value) {
			t.Fatalf("human output is missing %q: %q", value, raw)
		}
	}
	normalized := normalizeStage4Human(stdout) + normalizeStage4Human(stderr)
	digest := fmt.Sprintf("%x", sha256.Sum256([]byte(normalized)))
	want, ok := stage4HumanBaselineDigests[command]
	if !ok {
		t.Fatalf(
			"missing exact stage 4 human baseline for %s: digest=%s normalized=%q",
			command,
			digest,
			normalized,
		)
	}
	if digest != want {
		t.Fatalf(
			"stage 4 human baseline changed for %s: got=%s want=%s normalized=%q",
			command,
			digest,
			want,
			normalized,
		)
	}
}

func normalizeStage4Human(value string) string {
	value = normalizeHumanOutput(value)
	value = strings.ReplaceAll(value, `\`, "/")
	value = stage4UUIDPattern.ReplaceAllString(value, "<CREDENTIAL>")
	value = stage4TimePattern.ReplaceAllString(value, "<TIME>")
	value = stage4GeneratedUserPattern.ReplaceAllString(value, "<USER>")
	return stage4LinkPattern.ReplaceAllString(value, "<LINK>")
}
