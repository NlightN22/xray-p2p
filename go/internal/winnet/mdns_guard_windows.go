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
	mdnsGuardWaitTimeout     = 15 * time.Second
	mdnsGuardPollInterval    = 100 * time.Millisecond
	mdnsGuardRecheckInterval = 5 * time.Second

	mdnsIPv4Group = 0xe00000fb // 224.0.0.251
	mdnsPort      = 5353
)

// Windows announces itself over mDNS on every new interface, in bursts that can
// reach tens of thousands of packets per second on the TUN. Xray turns each one into a UDP
// flow and saturates the CPU, so the API stops answering. The filters keep the
// announcements from entering the TUN; they work whether or not Windows
// Firewall is on.
var mdnsGuard struct {
	mu     sync.Mutex
	engine windows.Handle
	luid   uint64
	box    *uint64 // heap copy of luid that a filter condition points to
}

// StartTunMDNSGuard blocks outbound mDNS on the named TUN adapter as soon as it
// appears, and again if it is recreated. The returned function removes the
// block and must be called once the adapter is no longer in use.
func StartTunMDNSGuard(ctx context.Context, tunName string) func() {
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer releaseTunMDNSGuard()
		watchTunMDNSGuard(ctx, tunName)
	}()
	return func() {
		cancel()
		<-done
	}
}

func watchTunMDNSGuard(ctx context.Context, tunName string) {
	appearBy := time.Now().Add(mdnsGuardWaitTimeout)
	warned := false
	for ctx.Err() == nil {
		err := ensureTunMDNSGuard(tunName)
		wait := mdnsGuardRecheckInterval
		switch {
		case err == nil:
			warned = false
		case errors.Is(err, ErrInterfaceNotFound) && time.Now().Before(appearBy):
			wait = mdnsGuardPollInterval
		case !warned:
			warned = true
			logging.Warn("mDNS guard failed", "interface", tunName, "err", err)
		}
		select {
		case <-ctx.Done():
		case <-time.After(wait):
		}
	}
}

// ensureTunMDNSGuard installs the block for the adapter with exactly this name.
func ensureTunMDNSGuard(tunName string) error {
	adapters, err := adapterInfos()
	if err != nil {
		return err
	}
	luid, ok := adapterLUIDByName(adapters, tunName)
	if !ok {
		return ErrInterfaceNotFound
	}
	mdnsGuard.mu.Lock()
	defer mdnsGuard.mu.Unlock()
	if mdnsGuard.engine != 0 && mdnsGuard.luid == luid {
		return nil
	}
	releaseMDNSGuardLocked()
	engine, err := openWFPEngine()
	if err != nil {
		return err
	}
	mdnsGuard.box = new(uint64)
	*mdnsGuard.box = luid
	if err := addWFPBlock(engine, "xp2p mDNS guard", mdnsGuardLayers(), mdnsGuardConditions(mdnsGuard.box)); err != nil {
		closeWFPEngine(engine)
		return fmt.Errorf("block mDNS on %s: %w", tunName, err)
	}
	mdnsGuard.engine, mdnsGuard.luid = engine, luid
	logging.Info("mDNS blocked on tun interface", "interface", tunName, "luid", luid)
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

func releaseTunMDNSGuard() {
	mdnsGuard.mu.Lock()
	defer mdnsGuard.mu.Unlock()
	releaseMDNSGuardLocked()
}

func releaseMDNSGuardLocked() {
	if mdnsGuard.engine != 0 {
		closeWFPEngine(mdnsGuard.engine)
	}
	mdnsGuard.engine, mdnsGuard.luid, mdnsGuard.box = 0, 0, nil
}

func mdnsGuardLayers() []windows.GUID {
	return []windows.GUID{wfpLayerALEAuthConnectV4, wfpLayerOutboundTransportV4}
}

// mdnsGuardConditions matches outbound UDP to 224.0.0.251:5353 on the interface
// with the given LUID. The caller keeps luid alive until the filters are added.
func mdnsGuardConditions(luid *uint64) []wfpCondition {
	return []wfpCondition{
		{fieldKey: wfpConditionIPProtocol, matchType: fwpMatchEqual, value: wfpValue{typ: fwpUint8, value: windows.IPPROTO_UDP}},
		{fieldKey: wfpConditionIPRemoteAddress, matchType: fwpMatchEqual, value: wfpValue{typ: fwpUint32, value: mdnsIPv4Group}},
		{fieldKey: wfpConditionIPRemotePort, matchType: fwpMatchEqual, value: wfpValue{typ: fwpUint16, value: mdnsPort}},
		{fieldKey: wfpConditionIPLocalInterface, matchType: fwpMatchEqual, value: wfpValue{typ: fwpUint64, value: uintptr(unsafe.Pointer(luid))}},
	}
}
