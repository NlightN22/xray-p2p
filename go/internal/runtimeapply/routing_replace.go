package runtimeapply

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
)

// routingReplaceDiff reports everything from the first difference and carries
// both full sets, because RoutingService cannot change a rule in position.
func routingReplaceDiff(current, candidate []map[string]any, currentByTag, candidateByTag map[string]map[string]any) Diff {
	currentTags, candidateTags := ruleTags(current), ruleTags(candidate)
	prefix := 0
	for prefix < len(currentTags) && prefix < len(candidateTags) && currentTags[prefix] == candidateTags[prefix] &&
		reflect.DeepEqual(currentByTag[currentTags[prefix]], candidateByTag[candidateTags[prefix]]) {
		prefix++
	}
	diff := Diff{
		Kind: DiffRoutingOnly, CandidateRuleTags: candidateTags,
		Replace: true, CurrentRules: current, CandidateRules: candidate,
	}
	for _, tag := range currentTags[prefix:] {
		diff.RemovedRuleTag = append(diff.RemovedRuleTag, tag)
		diff.RemovedRules = append(diff.RemovedRules, RoutingRuleChange{RuleTag: tag, Rule: currentByTag[tag]})
	}
	for _, tag := range candidateTags[prefix:] {
		diff.AddedRules = append(diff.AddedRules, RoutingRuleChange{RuleTag: tag, Rule: candidateByTag[tag]})
	}
	return diff
}

func replaceRoutingRules(ctx context.Context, applier RoutingApplier, diff Diff) error {
	err := applier.ReplaceRules(ctx, diff.CandidateRules)
	if err == nil {
		err = verifyRuleSet(ctx, applier, diff.CandidateRules)
	}
	if err == nil {
		return nil
	}
	// The call may have taken effect even when it reported an error.
	if rollbackErr := applier.ReplaceRules(ctx, diff.CurrentRules); rollbackErr != nil {
		return fmt.Errorf("replace routing rules: %w; rollback: %v", err, rollbackErr)
	}
	return fmt.Errorf("replace routing rules: %w", err)
}

// verifyRuleSet checks the order and the outbound of every running rule.
func verifyRuleSet(ctx context.Context, applier RoutingApplier, want []map[string]any) error {
	running, err := applier.ListRules(ctx)
	if err != nil {
		return fmt.Errorf("list routing rules: %w", err)
	}
	if len(running) != len(want) {
		return errors.New("routing rule count mismatch")
	}
	for index, rule := range want {
		ruleTag, _ := rule["ruleTag"].(string)
		outbound, _ := rule["outboundTag"].(string)
		if running[index].RuleTag != strings.TrimSpace(ruleTag) || running[index].Tag != strings.TrimSpace(outbound) {
			return fmt.Errorf("routing rule %s differs at position %d", strings.TrimSpace(ruleTag), index)
		}
	}
	return nil
}
