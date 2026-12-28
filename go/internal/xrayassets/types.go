package xrayassets

import (
	"time"

	ownedhttp "github.com/NlightN22/xray-p2p/go/internal/nethttp"
)

// Full geosite lists are around 100 MiB.
const maxDownloadSize = 256 * 1024 * 1024

// downloadTimeout bounds one asset download, including a slow body.
const downloadTimeout = 10 * time.Minute

// refreshTimeout bounds the replacement of a stale asset.
const refreshTimeout = 2 * time.Minute

type Config struct {
	Files []File
}

type File struct {
	Name       string
	URL        string
	StaleAfter time.Duration
}

type Options struct {
	AssetDir       string
	Role           string
	XrayConfigPath string
	HTTPClient     ownedhttp.Doer
}
