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

func TestMDNSGuardConditions(t *testing.T) {
	luid := uint64(0x1234)
	conditions := mdnsGuardConditions(&luid)
	want := map[windows.GUID]wfpValue{
		wfpConditionIPProtocol:       {typ: fwpUint8, value: windows.IPPROTO_UDP},
		wfpConditionIPRemoteAddress:  {typ: fwpUint32, value: 0xe00000fb},
		wfpConditionIPRemotePort:     {typ: fwpUint16, value: 5353},
		wfpConditionIPLocalInterface: {typ: fwpUint64, value: uintptr(unsafe.Pointer(&luid))},
	}
	if len(conditions) != len(want) {
		t.Fatalf("conditions = %d, want %d", len(conditions), len(want))
	}
	for _, c := range conditions {
		if c.matchType != fwpMatchEqual || c.value != want[c.fieldKey] {
			t.Fatalf("condition %v = %+v, want %+v", c.fieldKey, c.value, want[c.fieldKey])
		}
	}
	if len(mdnsGuardLayers()) != 2 {
		t.Fatalf("layers = %d, want 2", len(mdnsGuardLayers()))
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
	if err := addWFPBlock(engine, "xp2p mDNS guard test", mdnsGuardLayers(), mdnsGuardConditions(luid)); err != nil {
		if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
			t.Skip("filters need an elevated process")
		}
		t.Fatal(err)
	}
}
