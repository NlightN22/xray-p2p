//go:build linux

package openwrt

import (
	"context"
	"errors"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
)

// RoutePolicy describes the optional owned policy rule for tunnel CIDRs.
type RoutePolicy struct {
	Table    string
	Priority int
}

var (
	policyStateDir = "/var/run/xp2p"
	rtTablesPath   = "/etc/iproute2/rt_tables"
	policyMu       sync.Mutex
)

// SyncTunRules makes the owned rules match cidrs. A zero priority or an empty
// list removes every owned rule. Ownership is recorded per TUN in tmpfs, so it
// survives a process restart and disappears on reboot together with the rules.
func SyncTunRules(ctx context.Context, tun string, cidrs []string, policy RoutePolicy) error {
	tun = strings.TrimSpace(tun)
	if tun == "" || !isOpenWrtSystem() {
		return nil
	}
	policyMu.Lock()
	defer policyMu.Unlock()
	table := tableName(policy.Table)
	var desired []string
	if policy.Priority > 0 {
		for _, cidr := range cidrs {
			prefix, err := netip.ParsePrefix(strings.TrimSpace(cidr))
			if err != nil {
				continue
			}
			desired = append(desired, strings.Join([]string{prefix.Masked().String(), table, strconv.Itoa(policy.Priority)}, " "))
		}
	}
	statePath := filepath.Join(policyStateDir, tun+".rules")
	data, err := os.ReadFile(statePath)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	owned := strings.Split(strings.TrimSpace(string(data)), "\n")
	wanted := make(map[string]bool, len(desired))
	for _, entry := range desired {
		wanted[entry] = true
	}
	for _, entry := range owned {
		if fields := strings.Fields(entry); len(fields) == 3 && !wanted[entry] {
			removeRule(ctx, tun, fields[0], fields[1], fields[2])
		}
	}
	if len(desired) == 0 {
		if err := os.Remove(statePath); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	if err := os.MkdirAll(policyStateDir, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(statePath+".tmp", []byte(strings.Join(desired, "\n")+"\n"), 0o644); err != nil {
		return err
	}
	if err := os.Rename(statePath+".tmp", statePath); err != nil {
		return err
	}
	for _, entry := range desired {
		fields := strings.Fields(entry)
		if err := ensureRule(ctx, tun, fields[0], fields[1], fields[2]); err != nil {
			return err
		}
	}
	return nil
}

// tableName converts a configured table to the form `ip rule show` prints.
func tableName(table string) string {
	table = strings.TrimSpace(table)
	switch table {
	case "", "254":
		return "main"
	case "253":
		return "default"
	case "255":
		return "local"
	}
	data, err := os.ReadFile(rtTablesPath)
	if err != nil {
		return table
	}
	for _, line := range strings.Split(string(data), "\n") {
		if fields := strings.Fields(line); len(fields) >= 2 && fields[0] == table {
			return fields[1]
		}
	}
	return table
}

func ipFamily(cidr string) string {
	if strings.Contains(cidr, ":") {
		return "-6"
	}
	return "-4"
}

func ensureRule(ctx context.Context, tun, cidr, table, priority string) error {
	family := ipFamily(cidr)
	if table != "main" {
		if err := runCommandContext(ctx, "ip", family, "route", "replace", cidr, "dev", tun, "table", table); err != nil {
			return err
		}
	}
	out, err := captureCommandContext(ctx, "ip", family, "rule", "show")
	if err != nil {
		return err
	}
	if hasRule(out, cidr, table, priority) {
		return nil
	}
	return runCommandContext(ctx, "ip", family, "rule", "add", "to", cidr, "lookup", table, "priority", priority)
}

// removeRule is best effort: the route vanishes with the device and the rule
// may already be gone.
func removeRule(ctx context.Context, tun, cidr, table, priority string) {
	family := ipFamily(cidr)
	_ = runCommandContext(ctx, "ip", family, "rule", "del", "to", cidr, "lookup", table, "priority", priority)
	if table != "main" {
		_ = runCommandContext(ctx, "ip", family, "route", "del", cidr, "dev", tun, "table", table)
	}
}

func hasRule(output, cidr, table, priority string) bool {
	host := strings.TrimSuffix(strings.TrimSuffix(cidr, "/32"), "/128")
	for _, line := range strings.Split(output, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 || fields[0] != priority+":" {
			continue
		}
		var to, lookup string
		for i := 0; i+1 < len(fields); i++ {
			switch fields[i] {
			case "to":
				to = fields[i+1]
			case "lookup":
				lookup = fields[i+1]
			}
		}
		if lookup == table && (to == cidr || to == host) {
			return true
		}
	}
	return false
}
