//go:build windows || linux

package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"strings"
	"sync"
	"testing"

	routerconfig "github.com/NlightN22/xray-p2p/go/internal/xrayapi/proto/gen/routerconfig"
	routingcommand "github.com/NlightN22/xray-p2p/go/internal/xrayapi/proto/gen/routingcommand"
	"github.com/NlightN22/xray-p2p/go/internal/xrayrule"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/proto"
)

type fakeRoutingAPI struct {
	routingcommand.UnimplementedRoutingServiceServer
	mu    sync.Mutex
	rules []*routerconfig.RoutingRule
	tags  []*routingcommand.ListRuleItem
}

func startFakeRoutingAPI(t *testing.T) (*fakeRoutingAPI, string) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	api := &fakeRoutingAPI{}
	server := grpc.NewServer()
	routingcommand.RegisterRoutingServiceServer(server, api)
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(server.Stop)
	return api, listener.Addr().String()
}

// load makes the fake report the rules of a compiled config as running.
func (a *fakeRoutingAPI) load(t *testing.T, xrayJSON []byte) {
	t.Helper()
	var doc struct {
		Routing struct {
			Rules []struct {
				RuleTag     string `json:"ruleTag"`
				OutboundTag string `json:"outboundTag"`
			} `json:"rules"`
		} `json:"routing"`
	}
	if err := json.Unmarshal(xrayJSON, &doc); err != nil {
		t.Fatal(err)
	}
	for _, rule := range doc.Routing.Rules {
		a.tags = append(a.tags, &routingcommand.ListRuleItem{Tag: rule.OutboundTag, RuleTag: rule.RuleTag})
	}
}

func (a *fakeRoutingAPI) AddRule(_ context.Context, request *routingcommand.AddRuleRequest) (*routingcommand.AddRuleResponse, error) {
	var config routerconfig.Config
	if err := proto.Unmarshal(request.GetConfig().GetValue(), &config); err != nil {
		return nil, err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if !request.GetShouldAppend() {
		a.rules, a.tags = nil, nil
	}
	for _, rule := range config.GetRule() {
		a.rules = append(a.rules, rule)
		a.tags = append(a.tags, &routingcommand.ListRuleItem{Tag: rule.GetTag(), RuleTag: rule.GetRuleTag()})
	}
	return &routingcommand.AddRuleResponse{}, nil
}

func (a *fakeRoutingAPI) ListRule(context.Context, *routingcommand.ListRuleRequest) (*routingcommand.ListRuleResponse, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return &routingcommand.ListRuleResponse{Rules: a.tags}, nil
}

func (a *fakeRoutingAPI) controlPorts() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, rule := range a.rules {
		if rule.GetRuleTag() != xrayrule.ControlChannel("server") {
			continue
		}
		var ranges []string
		for _, r := range rule.GetPortList().GetRange() {
			ranges = append(ranges, fmt.Sprintf("%d-%d", r.GetFrom(), r.GetTo()))
		}
		return strings.Join(ranges, ",")
	}
	return ""
}
