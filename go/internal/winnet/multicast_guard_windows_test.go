//go:build windows

package winnet

import (
	"errors"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

func TestWFPFilterLayout(t *testing.T) {
	if unsafe.Sizeof(uintptr(0)) != 8 {
		t.Skip("layout sizes are checked on 64-bit Windows")
	}
	if got := unsafe.Sizeof(wfpFilter{}); got != 200 {
		t.Fatalf("FWPM_FILTER0 size = %d, want 200", got)
	}
	if got := unsafe.Sizeof(wfpSublayer{}); got != 72 {
		t.Fatalf("FWPM_SUBLAYER0 size = %d, want 72", got)
	}
	if got := unsafe.Sizeof(wfpCondition{}); got != 40 {
		t.Fatalf("FWPM_FILTER_CONDITION0 size = %d, want 40", got)
	}
}

func TestMulticastGuardRules(t *testing.T) {
	if multicastV4 != (wfpV4AddrMask{addr: 0xe0000000, mask: 0xf0000000}) {
		t.Fatalf("IPv4 group = %+v, want 224.0.0.0/4", multicastV4)
	}
	if multicastV6 != (wfpV6AddrMask{addr: [16]byte{0xff}, prefixLength: 8}) {
		t.Fatalf("IPv6 group = %+v, want ff00::/8", multicastV6)
	}
	luid := new(uint64) // heap: its address is compared as a uintptr
	rules := multicastGuardRules(luid)
	groups := map[windows.GUID]wfpValue{
		wfpLayerALEAuthConnectV4:    {typ: fwpV4AddrMaskType, value: uintptr(unsafe.Pointer(&multicastV4))},
		wfpLayerOutboundTransportV4: {typ: fwpV4AddrMaskType, value: uintptr(unsafe.Pointer(&multicastV4))},
		wfpLayerALEAuthConnectV6:    {typ: fwpV6AddrMaskType, value: uintptr(unsafe.Pointer(&multicastV6))},
		wfpLayerOutboundTransportV6: {typ: fwpV6AddrMaskType, value: uintptr(unsafe.Pointer(&multicastV6))},
	}
	if len(rules) != len(groups) {
		t.Fatalf("rules = %d, want %d", len(rules), len(groups))
	}
	for _, rule := range rules {
		group, ok := groups[rule.layer]
		if !ok {
			t.Fatalf("unexpected or repeated layer %v", rule.layer)
		}
		delete(groups, rule.layer)
		want := map[windows.GUID]wfpValue{
			wfpConditionIPProtocol:       {typ: fwpUint8, value: windows.IPPROTO_UDP},
			wfpConditionIPRemoteAddress:  group,
			wfpConditionIPLocalInterface: {typ: fwpUint64, value: uintptr(unsafe.Pointer(luid))},
		}
		if len(rule.conditions) != len(want) {
			t.Fatalf("conditions = %d, want %d", len(rule.conditions), len(want))
		}
		for _, c := range rule.conditions {
			if c.matchType != fwpMatchEqual || c.value != want[c.fieldKey] {
				t.Fatalf("condition %v = %+v, want %+v", c.fieldKey, c.value, want[c.fieldKey])
			}
		}
	}
}

func TestAdapterLUIDByNameMatchesExactly(t *testing.T) {
	adapters := []adapterInfo{{FriendlyName: "xp2ps-backup", Luid: 1}, {FriendlyName: "XP2PS", Luid: 2}}
	if luid, ok := adapterLUIDByName(adapters, "xp2ps"); !ok || luid != 2 {
		t.Fatalf("luid = %d, %v; want 2, true", luid, ok)
	}
	for _, name := range []string{"xp2p", ""} {
		if _, ok := adapterLUIDByName(adapters, name); ok {
			t.Fatalf("name %q matched by prefix", name)
		}
	}
}

func TestAddWFPBlockInDynamicSession(t *testing.T) {
	engine, err := openWFPEngine()
	if err != nil {
		if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
			t.Skip("filtering engine needs an elevated process")
		}
		t.Fatal(err)
	}
	defer closeWFPEngine(engine)
	luid := new(uint64)
	if err := addWFPBlock(engine, "xp2p multicast guard test", multicastGuardRules(luid)); err != nil {
		if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
			t.Skip("filters need an elevated process")
		}
		t.Fatal(err)
	}
}
