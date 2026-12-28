package xraylive

import (
	"errors"
	"fmt"
	"slices"

	"github.com/NlightN22/xray-p2p/go/internal/runtimeapply"
	"github.com/NlightN22/xray-p2p/go/internal/xrayapi"
)

// unsupportedResources reports handlers and rules the API cannot express, such
// as a socks outbound from a user snippet. They need a restart: an apply attempt would only
// fail and leave the change unapplied. Removed ones count too, because a
// rollback has to add them back.
func unsupportedResources(diff runtimeapply.Diff) error {
	var failures []error
	for _, change := range slices.Concat(diff.AddedOutbounds, diff.RemovedOutbounds) {
		if change.Outbound == nil {
			continue
		}
		if _, err := xrayapi.OutboundFromMap(change.Outbound); err != nil {
			failures = append(failures, fmt.Errorf("outbound %s: %w", change.Tag, err))
		}
	}
	for _, change := range slices.Concat(diff.AddedInbounds, diff.RemovedInbounds) {
		if change.Inbound == nil {
			continue
		}
		// A missing certificate is not cured by a restart; applying reports it.
		if _, err := xrayapi.InboundFromMap(change.Inbound); err != nil && !errors.Is(err, xrayapi.ErrInboundCertificate) {
			failures = append(failures, fmt.Errorf("inbound %s: %w", change.Tag, err))
		}
	}
	var rules []map[string]any
	for _, change := range slices.Concat(diff.AddedRules, diff.RemovedRules) {
		if change.Rule != nil {
			rules = append(rules, change.Rule)
		}
	}
	if err := xrayapi.ValidateRoutingRules(rules); err != nil {
		failures = append(failures, err)
	}
	return errors.Join(failures...)
}
