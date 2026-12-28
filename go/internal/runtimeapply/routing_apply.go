package runtimeapply

import (
	"context"
	"errors"
	"fmt"

	"github.com/NlightN22/xray-p2p/go/internal/xrayapi"
)

type RoutingApplier interface {
	AddRule(context.Context, map[string]any) error
	RemoveRule(context.Context, string) error
	ListRuleTags(context.Context) ([]string, error)
	ReplaceRules(context.Context, []map[string]any) error
	ListRules(context.Context) ([]xrayapi.RoutingRuleInfo, error)
}

func ApplyRoutingDiff(ctx context.Context, applier RoutingApplier, diff Diff) error {
	if diff.Kind != DiffRoutingOnly {
		return fmt.Errorf("routing runtime apply requires routing-only diff, got %s", diff.Kind)
	}
	if applier == nil {
		return errors.New("routing applier is nil")
	}
	if diff.Replace {
		return replaceRoutingRules(ctx, applier, diff)
	}

	removed := make([]map[string]any, 0, len(diff.RemovedRules))
	for _, change := range diff.RemovedRules {
		if err := applier.RemoveRule(ctx, change.RuleTag); err != nil {
			rollbackErr := rollbackRemoved(ctx, applier, removed)
			if rollbackErr != nil {
				return fmt.Errorf("remove routing rule %s: %w; rollback: %v", change.RuleTag, err, rollbackErr)
			}
			return fmt.Errorf("remove routing rule %s: %w", change.RuleTag, err)
		}
		removed = append(removed, change.Rule)
	}

	added := make([]map[string]any, 0, len(diff.AddedRules))
	for _, change := range diff.AddedRules {
		if err := applier.AddRule(ctx, change.Rule); err != nil {
			rollbackErr := errors.Join(rollbackAdded(ctx, applier, added), rollbackRemoved(ctx, applier, removed))
			if rollbackErr != nil {
				return fmt.Errorf("add routing rule %s: %w; rollback: %v", change.RuleTag, err, rollbackErr)
			}
			return fmt.Errorf("add routing rule %s: %w", change.RuleTag, err)
		}
		added = append(added, change.Rule)
	}
	if err := verifyRoutingDiff(ctx, applier, diff); err != nil {
		rollbackErr := errors.Join(rollbackAdded(ctx, applier, added), rollbackRemoved(ctx, applier, removed))
		if rollbackErr != nil {
			return fmt.Errorf("verify routing runtime apply: %w; rollback: %v", err, rollbackErr)
		}
		return fmt.Errorf("verify routing runtime apply: %w", err)
	}
	return nil
}

func verifyRoutingDiff(ctx context.Context, applier RoutingApplier, diff Diff) error {
	tags, err := applier.ListRuleTags(ctx)
	if err != nil {
		return fmt.Errorf("list routing rules: %w", err)
	}
	present := make(map[string]struct{}, len(tags))
	for _, tag := range tags {
		present[tag] = struct{}{}
	}
	for _, change := range diff.AddedRules {
		if _, ok := present[change.RuleTag]; !ok {
			return fmt.Errorf("added routing rule %s not found", change.RuleTag)
		}
	}
	added := make(map[string]struct{}, len(diff.AddedRules))
	for _, change := range diff.AddedRules {
		added[change.RuleTag] = struct{}{}
	}
	for _, change := range diff.RemovedRules {
		if _, readded := added[change.RuleTag]; readded {
			continue
		}
		if _, ok := present[change.RuleTag]; ok {
			return fmt.Errorf("removed routing rule %s still present", change.RuleTag)
		}
	}
	if len(diff.CandidateRuleTags) > 0 && !sameStringSet(tags, diff.CandidateRuleTags) {
		return fmt.Errorf("routing rule tags mismatch")
	}
	return nil
}

func sameStringSet(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	counts := make(map[string]int, len(left))
	for _, value := range left {
		counts[value]++
	}
	for _, value := range right {
		counts[value]--
		if counts[value] < 0 {
			return false
		}
	}
	return true
}

func rollbackAdded(ctx context.Context, applier RoutingApplier, added []map[string]any) error {
	var result error
	for i := len(added) - 1; i >= 0; i-- {
		tag, _ := added[i]["ruleTag"].(string)
		if tag == "" {
			continue
		}
		if err := applier.RemoveRule(ctx, tag); err != nil {
			result = errors.Join(result, err)
		}
	}
	return result
}

func rollbackRemoved(ctx context.Context, applier RoutingApplier, removed []map[string]any) error {
	var result error
	// Rules are appended, so the original order restores the original routing.
	for _, rule := range removed {
		if err := applier.AddRule(ctx, rule); err != nil {
			result = errors.Join(result, err)
		}
	}
	return result
}
