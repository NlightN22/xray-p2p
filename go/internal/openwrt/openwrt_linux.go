//go:build linux

package openwrt

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/NlightN22/xray-p2p/go/internal/logging"
)

type uciSection struct {
	name    string
	kind    string
	options map[string][]string
}

func (s uciSection) option(name string) string {
	values := s.options[name]
	if len(values) == 0 {
		return ""
	}
	return values[0]
}

func EnsureTunInterface(name, addr string) error {
	return EnsureTunInterfaceContext(context.Background(), name, addr)
}

func EnsureTunInterfaceContext(ctx context.Context, name, addr string) error {
	name = strings.TrimSpace(name)
	addr = strings.TrimSpace(addr)
	if name == "" {
		return errors.New("tun name is required for OpenWrt setup")
	}
	if addr == "" {
		return errors.New("tun address is required for OpenWrt setup")
	}
	if !isOpenWrtSystem() {
		return nil
	}
	if _, err := exec.LookPath("uci"); err != nil {
		return errors.New("uci command not found (OpenWrt required)")
	}

	section, exists, err := interfaceSection(ctx, name)
	if err != nil {
		return err
	}
	managed := section.option("xp2p_managed") == "1"
	if managed && section.kind == "interface" && section.option("device") == name &&
		section.option("proto") == "static" && len(section.options["ipaddr"]) == 1 && section.option("ipaddr") == addr {
		// A previous apply may have failed after the section was staged.
		return resumeInterface(ctx, name)
	}
	if exists && !managed {
		logging.Warn("OpenWrt interface exists and is not managed; overwriting", "interface", name)
	}

	if exists {
		if err := runCommandContext(ctx, "uci", "-q", "delete", "network."+name); err != nil {
			return err
		}
	}
	if err := runCommandContext(ctx, "uci", "set", fmt.Sprintf("network.%s=interface", name)); err != nil {
		return err
	}
	if err := runCommandContext(ctx, "uci", "set", fmt.Sprintf("network.%s.device=%s", name, name)); err != nil {
		return err
	}
	if err := runCommandContext(ctx, "uci", "set", fmt.Sprintf("network.%s.proto=static", name)); err != nil {
		return err
	}
	if err := runCommandContext(ctx, "uci", "add_list", fmt.Sprintf("network.%s.ipaddr=%s", name, addr)); err != nil {
		return err
	}
	if err := runCommandContext(ctx, "uci", "set", fmt.Sprintf("network.%s.xp2p_managed=1", name)); err != nil {
		return err
	}
	if err := runCommandContext(ctx, "uci", "commit", "network"); err != nil {
		return err
	}
	if err := runCommandContext(ctx, "ifup", name); err != nil {
		return err
	}

	logging.Info("OpenWrt TUN interface configured", "interface", name, "addr", addr)
	return nil
}

// resumeInterface finishes an apply that left changes uncommitted or netifd
// without a running interface. A healthy interface is not touched.
func resumeInterface(ctx context.Context, name string) error {
	// `uci changes` lists the whole package, not only the requested section.
	pending, err := captureCommandContext(ctx, "uci", "-q", "changes", "network")
	if err != nil {
		return fmt.Errorf("uci changes network: %w", err)
	}
	own, foreign := splitPendingChanges(pending, name)
	if own && foreign {
		logging.Warn("OpenWrt has other uncommitted network changes; interface setup not committed", "interface", name)
	}
	if own && !foreign {
		if err := runCommandContext(ctx, "uci", "commit", "network"); err != nil {
			return err
		}
	} else {
		status, err := captureCommandContext(ctx, "ubus", "call", "network.interface."+name, "status")
		if err == nil && !strings.Contains(strings.ReplaceAll(status, " ", ""), `"autostart":false`) {
			return nil
		}
	}
	return runCommandContext(ctx, "ifup", name)
}

func splitPendingChanges(changes, name string) (own, foreign bool) {
	section := "network." + name
	for _, line := range strings.Split(changes, "\n") {
		line = strings.TrimLeft(strings.TrimSpace(line), "-+^|~@")
		if line == "" {
			continue
		}
		rest, ok := strings.CutPrefix(line, section)
		if ok && (rest == "" || strings.ContainsRune(".=+-", rune(rest[0]))) {
			own = true
		} else {
			foreign = true
		}
	}
	return own, foreign
}

func EnsureTunRoute(name, cidr string) error {
	return EnsureTunRouteContext(context.Background(), name, cidr)
}

func EnsureTunRouteContext(ctx context.Context, name, cidr string) error {
	name = strings.TrimSpace(name)
	cidr = strings.TrimSpace(cidr)
	if name == "" || cidr == "" {
		return nil
	}
	if !isOpenWrtSystem() {
		return nil
	}
	if _, err := exec.LookPath("ip"); err != nil {
		return errors.New("ip command not found (OpenWrt required)")
	}
	var lastErr error
	for attempt := 0; attempt < 17; attempt++ {
		if err := runCommandContext(ctx, "ip", "route", "replace", cidr, "dev", name); err != nil {
			lastErr = err
			if isMissingDeviceError(err) {
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-time.After(300 * time.Millisecond):
				}
				continue
			}
			return err
		}
		return nil
	}
	if lastErr != nil {
		return lastErr
	}
	return nil
}

func RemoveTunRoute(name, cidr string) error {
	return RemoveTunRouteContext(context.Background(), name, cidr)
}

func RemoveTunRouteContext(ctx context.Context, name, cidr string) error {
	name = strings.TrimSpace(name)
	cidr = strings.TrimSpace(cidr)
	if name == "" || cidr == "" {
		return nil
	}
	if !isOpenWrtSystem() {
		return nil
	}
	if _, err := exec.LookPath("ip"); err != nil {
		return errors.New("ip command not found (OpenWrt required)")
	}
	if err := runCommandContext(ctx, "ip", "route", "del", cidr, "dev", name); err != nil {
		if isMissingRouteError(err) {
			return nil
		}
		return err
	}
	return nil
}

func RemoveTunInterfaceIfManaged(name string) error {
	return RemoveTunInterfaceIfManagedContext(context.Background(), name)
}

func RemoveTunInterfaceIfManagedContext(ctx context.Context, name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil
	}
	if !isOpenWrtSystem() {
		return nil
	}
	if _, err := exec.LookPath("uci"); err != nil {
		return errors.New("uci command not found (OpenWrt required)")
	}

	managed, exists, err := isManagedInterfaceContext(ctx, name)
	if err != nil {
		return err
	}
	if !exists {
		return nil
	}
	if !managed {
		logging.Info("OpenWrt interface not managed; skipping cleanup", "interface", name)
		return nil
	}

	// Best effort: netifd may never have loaded the section.
	if err := runCommandContext(ctx, "ifdown", name); err != nil {
		logging.Warn("OpenWrt interface down failed", "interface", name, "err", err)
	}
	if err := runCommandContext(ctx, "uci", "-q", "delete", "network."+name); err != nil {
		return err
	}
	if err := runCommandContext(ctx, "uci", "commit", "network"); err != nil {
		return err
	}
	if err := runCommandContext(ctx, "ubus", "call", "network", "reload"); err != nil {
		return err
	}
	logging.Info("OpenWrt TUN interface removed", "interface", name)
	return nil
}

func isManagedInterface(name string) (bool, bool, error) {
	return isManagedInterfaceContext(context.Background(), name)
}

func isManagedInterfaceContext(ctx context.Context, name string) (bool, bool, error) {
	section, exists, err := interfaceSection(ctx, name)
	return strings.TrimSpace(section.option("xp2p_managed")) == "1", exists, err
}

func interfaceSection(ctx context.Context, name string) (uciSection, bool, error) {
	out, err := captureCommandContext(ctx, "uci", "-q", "show", "network."+name)
	if strings.TrimSpace(out) == "" {
		return uciSection{}, false, nil
	}
	if err != nil {
		return uciSection{}, false, fmt.Errorf("uci show network.%s: %w", name, err)
	}
	sections := parseUCIShow(out)
	section, ok := sections[name]
	return section, ok, nil
}

func parseUCIShow(output string) map[string]uciSection {
	result := make(map[string]uciSection)
	lines := strings.Split(output, "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, "=", 2)
		if len(parts) != 2 {
			continue
		}
		key := strings.TrimSpace(parts[0])
		val := strings.TrimSpace(parts[1])
		chunks := strings.Split(key, ".")
		if len(chunks) < 2 {
			continue
		}
		sectionName := chunks[1]
		section := result[sectionName]
		section.name = sectionName
		if len(chunks) == 2 {
			section.kind = val
		} else {
			if section.options == nil {
				section.options = make(map[string][]string)
			}
			optionName := chunks[2]
			section.options[optionName] = parseUCIValues(val)
		}
		result[sectionName] = section
	}
	return result
}

func parseUCIValues(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	fields := strings.Fields(raw)
	values := make([]string, 0, len(fields))
	for _, f := range fields {
		values = append(values, strings.Trim(f, "\"'"))
	}
	return values
}

func isOpenWrtSystem() bool {
	if hasFile("/etc/openwrt_release") || hasFile("/etc/openwrt_version") {
		return true
	}

	data, err := os.ReadFile("/etc/os-release")
	if err != nil {
		return false
	}
	return strings.Contains(strings.ToLower(string(data)), "openwrt")
}

func hasFile(path string) bool {
	info, err := os.Stat(path)
	if err != nil {
		return false
	}
	return !info.IsDir()
}

func isMissingRouteError(err error) bool {
	if err == nil {
		return false
	}
	lower := strings.ToLower(err.Error())
	return strings.Contains(lower, "no such process") ||
		strings.Contains(lower, "not found") ||
		strings.Contains(lower, "can't find device") ||
		strings.Contains(lower, "cannot find device")
}

func isMissingDeviceError(err error) bool {
	if err == nil {
		return false
	}
	lower := strings.ToLower(err.Error())
	return strings.Contains(lower, "can't find device") || strings.Contains(lower, "cannot find device")
}
