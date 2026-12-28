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
		"changed": {kind: "bool"},
		"status":  {kind: "string"}, "path": {kind: "string"},
	},
	"xp2p client install": {
		"changed": {kind: "bool"},
		"status":  {kind: "string"}, "install_dir": {kind: "string"},
		"config_dir": {kind: "string"}, "host": {kind: "string"},
		"port": {kind: "string"}, "user": {kind: "string"},
	},
	"xp2p server debug bundle": {"path": {kind: "string"}},
	"xp2p server export":       {"path": {kind: "string"}},
	"xp2p server identity provision": {
		"changed": {kind: "bool"},
		"user_id": {kind: "string"}, "link": {kind: "string"},
	},
	"xp2p server import": {
		"changed": {kind: "bool"},
		"status":  {kind: "string"}, "path": {kind: "string"},
	},
	"xp2p server install": {
		"changed": {kind: "bool"},
		"status":  {kind: "string"}, "install_dir": {kind: "string"},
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
		"changed": {kind: "bool"},
		"user_id": {kind: "string"}, "password": {kind: "string"},
		"link": {kind: "string"}, "warnings": {kind: "array"},
	},
	"xp2p server user rotate": {
		"changed":    {kind: "bool"},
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
	"xp2p client debug bundle":       "c5db44663fe868951d61473cdc74a718f676fecd85723f1662857d9cd1d61931",
	"xp2p client deploy":             "ee2b60eb0b94bd086441dc4a49c4174d394551ddd950442a00c88163da19d5cb",
	"xp2p client export":             "d9e4758edcd7efbee70829e5916870a344bd046107c2b47ab191694ac75f48bd",
	"xp2p client import":             "82ddba2aa09cb268fb633520d5f5a53bbe4a62d5048d2673a0e7e295b1d04a14",
	"xp2p client install":            "8a15bdde9164d205cd78c7387f366cf5f43d3ac6222437c513275a0949c1df28",
	"xp2p server debug bundle":       "f0f304a6995cfc88e8c905aa292472e847e223852691807a6320c7bd35bc960c",
	"xp2p server export":             "8b8a07590189da0520c8ecb9f5e201a161704a71ac53ad0a7b78033102d0f21b",
	"xp2p server identity provision": "9246afc699fb24f5cce68cbe1425dff405cbe8568e51aa3484bee722440ee26f",
	"xp2p server import":             "e11472064cf7a52c0da0c24fef44db230e8f529fccff75d370ba882d778733f6",
	"xp2p server install":            "e3219126c7ee9006d9efe5465a26405d47cf3e023166479fc10695e45310e32f",
	"xp2p server user add":           "eab62d0f2a7849ce4294489db43c765df7869641cdf9faae03fa1e2140a44f45",
	"xp2p server user rotate":        "8fbfb216842eb34354047fdaf7cbb52b4fb59b3525161db1d56ae9b2a32044c5",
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
