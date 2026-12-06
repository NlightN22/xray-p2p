package runtimeapply

import "reflect"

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
	inbounds, err := classifyInbounds(beforeIn, afterIn)
	if err != nil || inbounds.Kind == DiffUnsupported {
		return inbounds, true, err
	}
	outbounds, err := classifyOutbounds(beforeOut, afterOut)
	if err != nil || outbounds.Kind == DiffUnsupported {
		return outbounds, true, err
	}
	return mergeDiffs(routes, inbounds, outbounds), true, nil
}
