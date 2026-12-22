package server

import (
	"context"
	"errors"
	"io"
	"net"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/NlightN22/xray-p2p/go/internal/controlplane"
	"github.com/NlightN22/xray-p2p/go/internal/logging"
)

const communicationPortsRefresh = 2 * time.Second

// portListener accepts on every communication port of the Live runtime.
type portListener struct {
	accepted chan net.Conn
	done     chan struct{}
	once     sync.Once
	mu       sync.Mutex
	open     map[string]portSocket
	name     string
	probe    bool
}

type portSocket struct {
	tcp net.Listener
	udp io.Closer
}

func acceptedPrefixes(load controlplane.RuntimeLoader) func() []string {
	return func() []string {
		rt, err := load()
		if err != nil {
			return []string{""}
		}
		if rt.Previous == nil {
			return []string{rt.Endpoint.Path}
		}
		return []string{rt.Endpoint.Path, rt.Previous.Path}
	}
}

func runtimePorts(fallback string, load controlplane.RuntimeLoader) []string {
	rt, err := load()
	if err != nil || rt.Endpoint.Port <= 0 {
		return []string{fallback}
	}
	ports := []string{strconv.Itoa(rt.Endpoint.Port)}
	if rt.Previous != nil && rt.Previous.Port > 0 && rt.Previous.Port != rt.Endpoint.Port {
		ports = append(ports, strconv.Itoa(rt.Previous.Port))
	}
	return ports
}

func listenRuntimePorts(ctx context.Context, fallback string, load controlplane.RuntimeLoader) net.Listener {
	return followPorts(ctx, "control", true, func() []string { return runtimePorts(fallback, load) })
}

// followPorts keeps a listener on the wanted ports; probe adds the UDP responder.
func followPorts(ctx context.Context, name string, probe bool, wanted func() []string) *portListener {
	l := &portListener{accepted: make(chan net.Conn), done: make(chan struct{}), open: map[string]portSocket{}, name: name, probe: probe}
	// A busy port must not end the loop: it is retried until it can be opened.
	if err := l.reconcile(wanted()); err != nil {
		logging.Warn(name+" listener start failed; retrying", "err", err)
	}
	go func() {
		ticker := time.NewTicker(communicationPortsRefresh)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-l.done:
				return
			case <-ticker.C:
				if err := l.reconcile(wanted()); err != nil {
					logging.Warn(name+" listener update failed", "err", err)
				}
			}
		}
	}()
	return l
}

// reconcile keeps the current sockets when a wanted port cannot be opened.
func (l *portListener) reconcile(ports []string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	select {
	case <-l.done:
		return nil
	default:
	}
	var failures []error
	for _, port := range ports {
		if _, ok := l.open[port]; ok {
			continue
		}
		tcp, err := net.Listen("tcp", ":"+port)
		if err != nil {
			failures = append(failures, err)
			continue
		}
		socket := portSocket{tcp: tcp}
		if l.probe {
			socket.udp = startUDPProbe(":" + port)
		}
		l.open[port] = socket
		logging.Info(l.name+" listener opened", "port", port)
		go l.accept(tcp)
	}
	if len(failures) > 0 {
		return errors.Join(failures...)
	}
	for port, socket := range l.open {
		if !slices.Contains(ports, port) {
			socket.close()
			delete(l.open, port)
			logging.Info(l.name+" listener closed", "port", port)
		}
	}
	return nil
}

func (s portSocket) close() {
	_ = s.tcp.Close()
	if s.udp != nil {
		_ = s.udp.Close()
	}
}

func (l *portListener) accept(tcp net.Listener) {
	for {
		conn, err := tcp.Accept()
		if err != nil {
			return
		}
		select {
		case l.accepted <- conn:
		case <-l.done:
			_ = conn.Close()
			return
		}
	}
}

func (l *portListener) Accept() (net.Conn, error) {
	select {
	case conn := <-l.accepted:
		return conn, nil
	case <-l.done:
		return nil, net.ErrClosed
	}
}

func (l *portListener) Close() error {
	l.once.Do(func() {
		close(l.done)
		l.mu.Lock()
		defer l.mu.Unlock()
		for port, socket := range l.open {
			socket.close()
			delete(l.open, port)
		}
	})
	return nil
}

func (l *portListener) Addr() net.Addr {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, socket := range l.open {
		return socket.tcp.Addr()
	}
	return &net.TCPAddr{}
}
