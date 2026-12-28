package runtimeapply

import (
	"context"
	"testing"
)

const (
	replaceCurrent = `{"routing":{"rules":[
		{"type":"field","ruleTag":"ntp","source":["192.168.1.0/24"],"port":123,"outboundTag":"proxy-a"},
		{"type":"field","ruleTag":"rest","port":"1-65535","outboundTag":"direct"}]}}`
	replaceCandidate = `{"routing":{"rules":[
		{"type":"field","ruleTag":"ntp","source":["192.168.1.0/24"],"port":123,"outboundTag":"proxy-b"},
		{"type":"field","ruleTag":"rest","port":"1-65535","outboundTag":"direct"}]}}`
)

func replaceFixture(t *testing.T) Diff {
	t.Helper()
	diff, err := ClassifyXrayConfigDiff([]byte(replaceCurrent), []byte(replaceCandidate))
	if err != nil || !diff.Replace {
		t.Fatalf("diff = %+v, err = %v", diff, err)
	}
	return diff
}

func TestApplyRoutingDiffReplacesWholeSetInOneCall(t *testing.T) {
	applier := newRecordingRoutingApplier("ntp", "rest")
	if err := ApplyRoutingDiff(context.Background(), applier, replaceFixture(t)); err != nil {
		t.Fatal(err)
	}
	if len(applier.calls) != 1 || applier.calls[0] != "replace" {
		t.Fatalf("calls = %v, want a single replace", applier.calls)
	}
	if applier.running[0].Tag != "proxy-b" || applier.running[1].RuleTag != "rest" {
		t.Fatalf("running = %+v", applier.running)
	}
}

func TestApplyRoutingDiffRestoresPreviousSetOnFailure(t *testing.T) {
	for name, applier := range map[string]*recordingRoutingApplier{
		"call":         {failReplaceAt: 1},
		"verification": {ignoreOutbound: true},
	} {
		if err := ApplyRoutingDiff(context.Background(), applier, replaceFixture(t)); err == nil {
			t.Fatalf("%s: expected error", name)
		}
		if applier.replaces != 2 {
			t.Fatalf("%s: replaces = %d, want apply and restore", name, applier.replaces)
		}
	}
}
