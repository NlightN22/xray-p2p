//go:build windows

package winnet

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/NlightN22/xray-p2p/go/internal/logging"
)

const (
	multicastGuardWaitTimeout     = 15 * time.Second
	multicastGuardPollInterval    = 100 * time.Millisecond
	multicastGuardRecheckInterval = 5 * time.Second
)

// Xray forwards a multicast datagram read from the TUN through its own socket,
// Windows can route that datagram back into the TUN, and Xray forwards it again.
// The loop saturates the CPU until the API stops answering. Windows sends such
// datagrams (mDNS, LLMNR, SSDP) on every new interface, so the filters keep all
// UDP multicast out of the TUN; they work whether or not Windows Firewall is on.
var multicastGuard struct {
	mu     sync.Mutex
	engine windows.Handle
	luid   uint64
	box    *uint64 // heap copy of luid that a filter condition points to
}

// StartTunMulticastGuard blocks outbound UDP multicast on the named TUN adapter as soon as it
// appears, and again if it is recreated. The returned function removes the
// block and must be called once the adapter is no longer in use.
func StartTunMulticastGuard(ctx context.Context, tunName string) func() {
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer releaseTunMulticastGuard()
		watchTunMulticastGuard(ctx, tunName)
	}()
	return func() {
		cancel()
		<-done
	}
}

func watchTunMulticastGuard(ctx context.Context, tunName string) {
	appearBy := time.Now().Add(multicastGuardWaitTimeout)
	warned := false
	for ctx.Err() == nil {
		err := ensureTunMulticastGuard(tunName)
		wait := multicastGuardRecheckInterval
		switch {
		case err == nil:
			warned = false
		case errors.Is(err, ErrInterfaceNotFound) && time.Now().Before(appearBy):
			wait = multicastGuardPollInterval
		case !warned:
			warned = true
			logging.Warn("multicast guard failed", "interface", tunName, "err", err)
		}
		select {
		case <-ctx.Done():
		case <-time.After(wait):
		}
	}
}

// ensureTunMulticastGuard installs the block for the adapter with exactly this name.
func ensureTunMulticastGuard(tunName string) error {
	adapters, err := adapterInfos()
	if err != nil {
		return err
	}
	luid, ok := adapterLUIDByName(adapters, tunName)
	if !ok {
		return ErrInterfaceNotFound
	}
	multicastGuard.mu.Lock()
	defer multicastGuard.mu.Unlock()
	if multicastGuard.engine != 0 && multicastGuard.luid == luid {
		return nil
	}
	releaseMulticastGuardLocked()
	engine, err := openWFPEngine()
	if err != nil {
		return err
	}
	multicastGuard.box = new(uint64)
	*multicastGuard.box = luid
	if err := addWFPBlock(engine, "xp2p multicast guard", multicastGuardRules(multicastGuard.box)); err != nil {
		closeWFPEngine(engine)
		return fmt.Errorf("block multicast on %s: %w", tunName, err)
	}
	multicastGuard.engine, multicastGuard.luid = engine, luid
	logging.Info("multicast blocked on tun interface", "interface", tunName, "luid", luid)
	return nil
}

func adapterLUIDByName(adapters []adapterInfo, name string) (uint64, bool) {
	name = strings.TrimSpace(name)
	for _, adapter := range adapters {
		if name != "" && strings.EqualFold(adapter.FriendlyName, name) {
			return adapter.Luid, true
		}
	}
	return 0, false
}

func releaseTunMulticastGuard() {
	multicastGuard.mu.Lock()
	defer multicastGuard.mu.Unlock()
	releaseMulticastGuardLocked()
}

func releaseMulticastGuardLocked() {
	if multicastGuard.engine != 0 {
		closeWFPEngine(multicastGuard.engine)
	}
	multicastGuard.engine, multicastGuard.luid, multicastGuard.box = 0, 0, nil
}

// The conditions point at these, so they must not live on a stack.
var (
	multicastV4 = wfpV4AddrMask{addr: 0xe0000000, mask: 0xf0000000}    // 224.0.0.0/4
	multicastV6 = wfpV6AddrMask{addr: [16]byte{0xff}, prefixLength: 8} // ff00::/8
)

// multicastGuardRules blocks outbound UDP multicast on the interface with the
// given LUID. The caller keeps luid alive until the filters are added.
func multicastGuardRules(luid *uint64) []wfpRule {
	conditions := func(typ uint32, group unsafe.Pointer) []wfpCondition {
		return []wfpCondition{
			{fieldKey: wfpConditionIPProtocol, matchType: fwpMatchEqual, value: wfpValue{typ: fwpUint8, value: windows.IPPROTO_UDP}},
			{fieldKey: wfpConditionIPRemoteAddress, matchType: fwpMatchEqual, value: wfpValue{typ: typ, value: uintptr(group)}},
			{fieldKey: wfpConditionIPLocalInterface, matchType: fwpMatchEqual, value: wfpValue{typ: fwpUint64, value: uintptr(unsafe.Pointer(luid))}},
		}
	}
	v4 := conditions(fwpV4AddrMaskType, unsafe.Pointer(&multicastV4))
	v6 := conditions(fwpV6AddrMaskType, unsafe.Pointer(&multicastV6))
	return []wfpRule{
		{layer: wfpLayerALEAuthConnectV4, conditions: v4},
		{layer: wfpLayerOutboundTransportV4, conditions: v4},
		{layer: wfpLayerALEAuthConnectV6, conditions: v6},
		{layer: wfpLayerOutboundTransportV6, conditions: v6},
	}
}
