//go:build windows

package winnet

import (
	"fmt"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	modFwpuclnt = windows.NewLazySystemDLL("fwpuclnt.dll")

	procFwpmEngineOpen0        = modFwpuclnt.NewProc("FwpmEngineOpen0")
	procFwpmEngineClose0       = modFwpuclnt.NewProc("FwpmEngineClose0")
	procFwpmTransactionBegin0  = modFwpuclnt.NewProc("FwpmTransactionBegin0")
	procFwpmTransactionCommit0 = modFwpuclnt.NewProc("FwpmTransactionCommit0")
	procFwpmTransactionAbort0  = modFwpuclnt.NewProc("FwpmTransactionAbort0")
	procFwpmSubLayerAdd0       = modFwpuclnt.NewProc("FwpmSubLayerAdd0")
	procFwpmFilterAdd0         = modFwpuclnt.NewProc("FwpmFilterAdd0")
)

// Constants from fwptypes.h and fwpmtypes.h.
const (
	rpcCAuthnWinNT         = 10 // RPC_C_AUTHN_WINNT
	fwpmSessionFlagDynamic = 1  // FWPM_SESSION_FLAG_DYNAMIC

	fwpUint8  = 1 // FWP_UINT8
	fwpUint16 = 2 // FWP_UINT16
	fwpUint32 = 3 // FWP_UINT32
	fwpUint64 = 4 // FWP_UINT64

	fwpMatchEqual  = 0      // FWP_MATCH_EQUAL
	fwpActionBlock = 0x1001 // FWP_ACTION_BLOCK
)

// Layer and condition keys from fwpmu.h.
var (
	wfpLayerALEAuthConnectV4    = windows.GUID{Data1: 0xc38d57d1, Data2: 0x05a7, Data3: 0x4c33, Data4: [8]byte{0x90, 0x4f, 0x7f, 0xbc, 0xee, 0xe6, 0x0e, 0x82}}
	wfpLayerOutboundTransportV4 = windows.GUID{Data1: 0x09e61aea, Data2: 0xd214, Data3: 0x46e2, Data4: [8]byte{0x9b, 0x21, 0xb2, 0x6b, 0x0b, 0x2f, 0x28, 0xc8}}

	wfpConditionIPLocalInterface = windows.GUID{Data1: 0x4cd62a49, Data2: 0x59c3, Data3: 0x4969, Data4: [8]byte{0xb7, 0xf3, 0xbd, 0xa5, 0xd3, 0x28, 0x90, 0xa4}}
	wfpConditionIPProtocol       = windows.GUID{Data1: 0x3971ef2b, Data2: 0x623e, Data3: 0x4f9a, Data4: [8]byte{0x8c, 0xb1, 0x6e, 0x79, 0xb8, 0x06, 0xb9, 0xa7}}
	wfpConditionIPRemoteAddress  = windows.GUID{Data1: 0xb235ae9a, Data2: 0x1d64, Data3: 0x49b8, Data4: [8]byte{0xa4, 0x4c, 0x5f, 0xf3, 0xd9, 0x09, 0x50, 0x45}}
	wfpConditionIPRemotePort     = windows.GUID{Data1: 0xc35a604d, Data2: 0xd22b, Data3: 0x4e1a, Data4: [8]byte{0x91, 0xb4, 0x68, 0xf6, 0x74, 0xee, 0x67, 0x4b}}
)

type wfpDisplayData struct {
	name        *uint16
	description *uint16
}

type wfpSession struct {
	sessionKey           windows.GUID
	displayData          wfpDisplayData
	flags                uint32
	txnWaitTimeoutInMSec uint32
	processID            uint32
	sid                  *windows.SID
	username             *uint16
	kernelMode           int32
}

type wfpByteBlob struct {
	size uint32
	data *byte
}

// wfpValue is FWP_VALUE0 and FWP_CONDITION_VALUE0: a type and a union that
// holds a scalar of at most 32 bits or a pointer.
type wfpValue struct {
	typ   uint32
	value uintptr
}

type wfpSublayer struct {
	key          windows.GUID
	displayData  wfpDisplayData
	flags        uint32
	providerKey  *windows.GUID
	providerData wfpByteBlob
	weight       uint16
}

type wfpCondition struct {
	fieldKey  windows.GUID
	matchType uint32
	value     wfpValue
}

type wfpAction struct {
	typ uint32
	key windows.GUID
}

type wfpFilter struct {
	key                 windows.GUID
	displayData         wfpDisplayData
	flags               uint32
	providerKey         *windows.GUID
	providerData        wfpByteBlob
	layerKey            windows.GUID
	subLayerKey         windows.GUID
	weight              wfpValue
	numFilterConditions uint32
	filterCondition     *wfpCondition
	action              wfpAction
	_                   uint32 // C aligns the union that follows to 8 bytes
	providerContextKey  windows.GUID
	reserved            *windows.GUID
	_                   [8 - unsafe.Sizeof(uintptr(0))]byte
	filterID            uint64
	effectiveWeight     wfpValue
}

func wfpResult(r1, _ uintptr, _ error) error {
	if r1 != 0 {
		return windows.Errno(r1)
	}
	return nil
}

func wfpName(s string) *uint16 {
	p, _ := windows.UTF16PtrFromString(s)
	return p
}

// openWFPEngine opens a dynamic session: its sublayers and filters disappear
// when the handle is closed or the process exits.
func openWFPEngine() (windows.Handle, error) {
	session := wfpSession{
		displayData: wfpDisplayData{name: wfpName("xp2p")},
		flags:       fwpmSessionFlagDynamic,
	}
	var engine windows.Handle
	err := wfpResult(procFwpmEngineOpen0.Call(0, rpcCAuthnWinNT, 0, uintptr(unsafe.Pointer(&session)), uintptr(unsafe.Pointer(&engine))))
	if err != nil {
		return 0, fmt.Errorf("open filtering engine: %w", err)
	}
	return engine, nil
}

func closeWFPEngine(engine windows.Handle) {
	procFwpmEngineClose0.Call(uintptr(engine))
}

// addWFPBlock installs one sublayer with a block filter per layer in a
// transaction, so that the filters take effect all at once.
func addWFPBlock(engine windows.Handle, name string, layers []windows.GUID, conditions []wfpCondition) (err error) {
	if err := wfpResult(procFwpmTransactionBegin0.Call(uintptr(engine), 0)); err != nil {
		return fmt.Errorf("begin filter transaction: %w", err)
	}
	defer func() {
		if err != nil {
			procFwpmTransactionAbort0.Call(uintptr(engine))
		}
	}()
	sublayer := wfpSublayer{displayData: wfpDisplayData{name: wfpName(name)}, weight: 0xffff}
	if sublayer.key, err = windows.GenerateGUID(); err != nil {
		return err
	}
	if err = wfpResult(procFwpmSubLayerAdd0.Call(uintptr(engine), uintptr(unsafe.Pointer(&sublayer)), 0)); err != nil {
		return fmt.Errorf("add sublayer: %w", err)
	}
	for _, layer := range layers {
		filter := wfpFilter{
			displayData:         wfpDisplayData{name: wfpName(name)},
			layerKey:            layer,
			subLayerKey:         sublayer.key,
			weight:              wfpValue{typ: fwpUint8, value: 15},
			numFilterConditions: uint32(len(conditions)),
			filterCondition:     &conditions[0],
			action:              wfpAction{typ: fwpActionBlock},
		}
		if err = wfpResult(procFwpmFilterAdd0.Call(uintptr(engine), uintptr(unsafe.Pointer(&filter)), 0, 0)); err != nil {
			return fmt.Errorf("add filter: %w", err)
		}
	}
	if err = wfpResult(procFwpmTransactionCommit0.Call(uintptr(engine))); err != nil {
		return fmt.Errorf("commit filters: %w", err)
	}
	runtime.KeepAlive(conditions)
	return nil
}
