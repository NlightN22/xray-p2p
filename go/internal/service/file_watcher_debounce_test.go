package service

import (
	"testing"
	"time"
)

func TestFileWatcherRescheduleExpiredCallback(t *testing.T) {
	f := &fileWatcher{
		pending:  make(chan string, 4),
		timers:   make(map[string]*time.Timer),
		debounce: time.Millisecond,
	}
	f.mu.Lock()
	f.scheduleLocked("config")
	// Keep the expired callback waiting for the mutex while scheduling its successor.
	time.Sleep(20 * time.Millisecond)
	f.debounce = time.Hour
	f.scheduleLocked("config")
	successor := f.timers["config"]
	f.mu.Unlock()
	select {
	case <-f.pending:
	case <-time.After(time.Second):
		t.Fatal("expired callback did not finish")
	}
	f.mu.Lock()
	if f.timers["config"] != successor {
		f.mu.Unlock()
		t.Fatal("expired callback removed its successor")
	}
	f.closing = true
	if successor.Stop() {
		f.timerWG.Done()
	}
	delete(f.timers, "config")
	f.mu.Unlock()
	joined := make(chan struct{})
	go func() {
		f.timerWG.Wait()
		close(joined)
	}()
	select {
	case <-joined:
	case <-time.After(time.Second):
		t.Fatal("debounce callbacks did not join")
	}
}
