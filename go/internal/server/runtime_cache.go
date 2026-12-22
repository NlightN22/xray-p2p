package server

import (
	"os"
	"sync"
	"time"

	"github.com/NlightN22/xray-p2p/go/internal/controlplane"
)

// cachedRuntime parses the runtime file again only after it changes, so that
// public requests cannot make the server reparse it.
func cachedRuntime(path string, load controlplane.RuntimeLoader) controlplane.RuntimeLoader {
	var mu sync.Mutex
	var cached controlplane.Runtime
	var modified time.Time
	var size int64
	valid := false
	return func() (controlplane.Runtime, error) {
		mu.Lock()
		defer mu.Unlock()
		info, err := os.Stat(path)
		if err != nil {
			valid = false
			return controlplane.Runtime{}, err
		}
		if valid && info.ModTime().Equal(modified) && info.Size() == size {
			return cached, nil
		}
		value, err := load()
		if err != nil {
			valid = false
			return controlplane.Runtime{}, err
		}
		cached, modified, size, valid = value, info.ModTime(), info.Size(), true
		return cached, nil
	}
}
