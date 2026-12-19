package config

// ServerXHTTPConfig describes the managed public XHTTP listener.
type ServerXHTTPConfig struct {
	Path string `koanf:"path"`
	Mode string `koanf:"mode"`
	Host string `koanf:"host"`
}
