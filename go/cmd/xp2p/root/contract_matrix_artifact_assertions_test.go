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
	"xp2p client debug bundle":       "8c04da4bb03feeba2068ebac3d1fe207bec1559a87554ba20d1552272e60d325",
	"xp2p client deploy":             "9ecfff588aa73ddf86cefd9f93537d81f9a670628c0f7a6b13775a72a22b206e",
	"xp2p client export":             "d816db4a6de4e47b8046061258ddadc7b6c7f66f8f83299dc273ad6bf5582bd9",
	"xp2p client import":             "bb1caf692f0887cc110f01b35d035b69e6f03fd535ae40a068440c2a6d3975b0",
	"xp2p client install":            "e3d4a6460c1f0d910b06dc8cca00032b1e876558dd98db4a9a0c9a1a9786cb4c",
	"xp2p server debug bundle":       "bc804d2e088900ecf37cb2d6b494b201772786222467f1b523cd7e346d38f191",
	"xp2p server export":             "d08810b5c91efa1ecaf417ea46f25ad649e7e7fba427ab47afee283d3b85463d",
	"xp2p server identity provision": "6325da9bb30e2d691610db21312a352c5a765c06949fbd0208b3d9a569f7bede",
	"xp2p server import":             "c7bebb8b4d6b590847a57d037fbe51b267de1158feb07b44939f8d829b2d5401",
	"xp2p server install":            "da1f10efc9be654393143b6d850998c3402bfdfa932d27b922ddb0207f3c3614",
	"xp2p server user add":           "43ff0d9c93f16d5b6eb7e01be419a9eaa8bb42fe6b4732b164fb8d13159a0cb7",
	"xp2p server user rotate":        "ffa5dbd74dcbc512f0af3742763c8d8fff392ada92b82232e686a8daee587116",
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
