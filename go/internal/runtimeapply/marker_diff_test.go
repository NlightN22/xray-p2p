package runtimeapply

import (
	"slices"
	"testing"
)

// A channel that sorts first takes the first marker and moves the existing one.
func TestClassifyXrayConfigDiffRewritesReassignedDiagnosticsMarkers(t *testing.T) {
	current := []byte(`{"routing":{"rules":[
		{"ruleTag":"marker-b","ip":["127.255.0.1/32"],"outboundTag":"b"},
		{"ruleTag":"reverse-b","outboundTag":"b"}]}}`)
	candidate := []byte(`{"routing":{"rules":[
		{"ruleTag":"marker-a","ip":["127.255.0.1/32"],"outboundTag":"a"},
		{"ruleTag":"marker-b","ip":["127.255.0.2/32"],"outboundTag":"b"},
		{"ruleTag":"reverse-a","outboundTag":"a"},
		{"ruleTag":"reverse-b","outboundTag":"b"}]}}`)

	diff, err := ClassifyXrayConfigDiff(current, candidate)
	if err != nil {
		t.Fatalf("ClassifyXrayConfigDiff: %v", err)
	}
	if diff.Kind != DiffRoutingOnly {
		t.Fatalf("kind = %s (%s), want routing only", diff.Kind, diff.Reason)
	}
	if want := []string{"marker-b", "reverse-b"}; !slices.Equal(diff.RemovedRuleTag, want) {
		t.Fatalf("removed = %v, want %v", diff.RemovedRuleTag, want)
	}
	var added []string
	for _, change := range diff.AddedRules {
		added = append(added, change.RuleTag)
	}
	if want := []string{"marker-a", "marker-b", "reverse-a", "reverse-b"}; !slices.Equal(added, want) {
		t.Fatalf("added = %v, want %v", added, want)
	}
}
