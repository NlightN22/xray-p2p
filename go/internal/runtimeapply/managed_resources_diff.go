package runtimeapply

import (
	"maps"
	"reflect"
)

// Native reverse registration may change listeners and their routing together.
func classifyManagedResourcesDiff(current, candidate []byte) (Diff, bool, error) {
	before, err := parseJSONDocument(current)
	if err != nil {
		return Diff{}, false, err
	}
	after, err := parseJSONDocument(candidate)
	if err != nil {
		return Diff{}, false, err
	}
	beforeRules, ok, err := detachRoutingRules(before)
	if err != nil || !ok {
		return Diff{}, false, err
	}
	afterRules, ok, err := detachRoutingRules(after)
	if err != nil || !ok {
		return Diff{}, false, err
	}
	beforeIn, ok, err := detachTopLevelObjectArray(before, "inbounds")
	if err != nil || !ok {
		return Diff{}, false, err
	}
	afterIn, ok, err := detachTopLevelObjectArray(after, "inbounds")
	if err != nil || !ok {
		return Diff{}, false, err
	}
	beforeOut, ok, err := detachTopLevelObjectArray(before, "outbounds")
	if err != nil || !ok {
		return Diff{}, false, err
	}
	afterOut, ok, err := detachTopLevelObjectArray(after, "outbounds")
	if err != nil || !ok {
		return Diff{}, false, err
	}
	if !reflect.DeepEqual(before, after) {
		return Diff{}, false, nil
	}
	routes, err := classifyRoutingRules(beforeRules, afterRules)
	if err != nil || routes.Kind == DiffUnsupported {
		return routes, true, err
	}
	// Changed clients are applied one by one: a replaced inbound loses its
	// reverse tunnels.
	inbounds, usersOnly, err := classifyInboundUsers(cloneObjects(beforeIn), cloneObjects(afterIn))
	if err == nil && !usersOnly {
		inbounds, err = classifyInbounds(beforeIn, afterIn)
	}
	if err != nil || inbounds.Kind == DiffUnsupported {
		return inbounds, true, err
	}
	outbounds, err := classifyOutbounds(beforeOut, afterOut)
	if err != nil || outbounds.Kind == DiffUnsupported {
		return outbounds, true, err
	}
	return mergeDiffs(routes, inbounds, outbounds), true, nil
}

// cloneObjects keeps the originals intact while clients are detached.
func cloneObjects(items []map[string]any) []map[string]any {
	out := make([]map[string]any, 0, len(items))
	for _, item := range items {
		copied := maps.Clone(item)
		if settings, ok := item["settings"].(map[string]any); ok {
			copied["settings"] = maps.Clone(settings)
		}
		out = append(out, copied)
	}
	return out
}
