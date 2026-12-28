// Package config loads xp2p configuration from defaults, files, environment variables, and explicit overrides.
package config

import "errors"

const defaultEnvPrefix = "XP2P_"

var ErrConfigParse = errors.New("config: parse error")

var defaultValues = map[string]any{
	"logging.level":                          "info",
	"logging.format":                         "text",
	"server.port":                            "62022",
	"server.trojan_port":                     "58443",
	"server.listen":                          "",
	"server.public_port":                     "",
	"server.subscription_name":               "",
	"server.profile":                         "trojan-tls",
	"server.install_dir":                     "",
	"server.config_dir":                      "config-server",
	"server.mode":                            "auto",
	"server.cert_store":                      "",
	"server.certificate":                     "",
	"server.key":                             "",
	"server.host":                            "",
	"server.tun_enabled":                     false,
	"server.tun_name":                        "xp2ps",
	"server.tun_mtu":                         1500,
	"server.tun_addr":                        "198.18.0.5/30",
	"server.identity_provider.interval":      "15m",
	"server.identity_provider.max_cache_age": "24h",
	"client.install_dir":                     "",
	"client.config_dir":                      "config-client",
	"client.server_address":                  "",
	"client.server_port":                     "8443",
	"client.diag_port":                       "62023",
	"client.user":                            "",
	"client.password":                        "",
	"client.server_name":                     "",
	"client.allow_insecure":                  false,
	"client.socks_address":                   "127.0.0.1:51180",
	"client.tun_enabled":                     true,
	"client.tun_name":                        "xp2pc",
	"client.tun_mtu":                         1500,
	"client.tun_addr":                        "198.18.0.1/30",
	"client.route_table":                     "main",
	"client.policy_priority":                 0,
	"client.tun_mode":                        "split",
	"client.dns_servers":                     []string{},
	"client.full_tunnel_verbose":             false,
	"client.full_tunnel_tag":                 "",
}

// Config represents the top-level application configuration.
type Config struct {
	Logging    LoggingConfig    `koanf:"logging"`
	Server     ServerConfig     `koanf:"server"`
	Client     ClientConfig     `koanf:"client"`
	XrayAssets XrayAssetsConfig `koanf:"xray_assets"`
}

// LoggingConfig holds logging related settings.
type LoggingConfig struct {
	Level  string `koanf:"level"`
	Format string `koanf:"format"`
}

// ServerConfig holds server settings.
type ServerConfig struct {
	Port string `koanf:"port"`
	// CommunicationPath prefixes control URLs; the previous values are served until retired.
	CommunicationPath         string `koanf:"communication_path"`
	PreviousCommunicationPort string `koanf:"previous_communication_port"`
	PreviousCommunicationPath string `koanf:"previous_communication_path"`
	// SubscriptionPort serves per-user subscription URLs; empty disables them.
	SubscriptionPort string `koanf:"subscription_port"`
	TrojanPort       string `koanf:"trojan_port"`
	// SubscriptionName is a short server name; when set, subscriptions show
	// "Person · name" instead of the user label.
	SubscriptionName string `koanf:"subscription_name"`
	// DNS resolves port 53 traffic of tunnel users on the server.
	DNS ServerDNSConfig `koanf:"dns"`
	// Listen and PublicPort support a fronting proxy: the address of the tunnel
	// inbound and the port published to clients. Empty keeps the defaults.
	Listen           string                 `koanf:"listen"`
	PublicPort       string                 `koanf:"public_port"`
	Profile          string                 `koanf:"profile"`
	XHTTP            ServerXHTTPConfig      `koanf:"xhttp"`
	InstallDir       string                 `koanf:"install_dir"`
	ConfigDir        string                 `koanf:"config_dir"`
	Mode             string                 `koanf:"mode"`
	CertificateStore string                 `koanf:"cert_store"`
	CertificateFile  string                 `koanf:"certificate"`
	KeyFile          string                 `koanf:"key"`
	Host             string                 `koanf:"host"`
	TunEnabled       bool                   `koanf:"tun_enabled"`
	TunName          string                 `koanf:"tun_name"`
	TunMTU           int                    `koanf:"tun_mtu"`
	TunAddr          string                 `koanf:"tun_addr"`
	IdentityProvider IdentityProviderConfig `koanf:"identity_provider"`
}

// ServerDNSConfig enables split DNS when Servers is not empty.
type ServerDNSConfig struct {
	// Servers resolve every name outside the zones.
	Servers []string `koanf:"servers" json:"servers,omitempty"`
	// Users limits interception to these user labels; empty covers all users.
	Users []string        `koanf:"users" json:"users,omitempty"`
	Zones []ServerDNSZone `koanf:"zones" json:"zones,omitempty"`
}

// ServerDNSZone resolves its domains by one server, reached through an outbound.
type ServerDNSZone struct {
	Domains []string `koanf:"domains" json:"domains,omitempty"`
	Server  string   `koanf:"server" json:"server,omitempty"`
	// Via is an outbound tag, such as a reverse tunnel; empty dials directly.
	Via string `koanf:"via" json:"via,omitempty"`
}

// IdentityProviderConfig holds optional server directory provider settings.
type IdentityProviderConfig struct {
	InstanceID  string             `koanf:"instance_id" json:"instance_id,omitempty"`
	Kind        string             `koanf:"kind" json:"kind,omitempty"`
	Secret      string             `koanf:"secret" json:"secret,omitempty"`
	Interval    string             `koanf:"interval" json:"interval,omitempty"`
	MaxCacheAge string             `koanf:"max_cache_age" json:"max_cache_age,omitempty"`
	GroupIDs    []string           `koanf:"group_ids" json:"group_ids,omitempty"`
	LDAP        LDAPProviderConfig `koanf:"ldap" json:"ldap,omitempty"`
	SCIM        SCIMProviderConfig `koanf:"scim" json:"scim,omitempty"`
}

// LDAPProviderConfig describes one LDAP directory source.
type LDAPProviderConfig struct {
	URL                  string `koanf:"url" json:"url,omitempty"`
	BaseDN               string `koanf:"base_dn" json:"base_dn,omitempty"`
	BindDN               string `koanf:"bind_dn" json:"bind_dn,omitempty"`
	UserFilter           string `koanf:"user_filter" json:"user_filter,omitempty"`
	GroupFilter          string `koanf:"group_filter" json:"group_filter,omitempty"`
	SubjectAttribute     string `koanf:"subject_attribute" json:"subject_attribute,omitempty"`
	MembershipAttribute  string `koanf:"membership_attribute" json:"membership_attribute,omitempty"`
	DisplayNameAttribute string `koanf:"display_name_attribute" json:"display_name_attribute,omitempty"`
	PageSize             int    `koanf:"page_size" json:"page_size,omitempty"`
	Timeout              string `koanf:"timeout" json:"timeout,omitempty"`
	InsecureTLS          bool   `koanf:"insecure_tls" json:"insecure_tls,omitempty"`
}

// SCIMProviderConfig describes a Keycloak Admin API directory source.
type SCIMProviderConfig struct {
	Endpoint    string `koanf:"endpoint" json:"endpoint,omitempty"`
	ClientID    string `koanf:"client_id" json:"client_id,omitempty"`
	Timeout     string `koanf:"timeout" json:"timeout,omitempty"`
	TokenURL    string `koanf:"token_url" json:"token_url,omitempty"`
	PageSize    int    `koanf:"page_size" json:"page_size,omitempty"`
	InsecureTLS bool   `koanf:"insecure_tls" json:"insecure_tls,omitempty"`
}

// ClientConfig holds client installation settings.
type ClientConfig struct {
	InstallDir        string   `koanf:"install_dir"`
	ConfigDir         string   `koanf:"config_dir"`
	ServerAddress     string   `koanf:"server_address"`
	ServerPort        string   `koanf:"server_port"`
	DiagPort          string   `koanf:"diag_port"`
	User              string   `koanf:"user"`
	Password          string   `koanf:"password"`
	ServerName        string   `koanf:"server_name"`
	AllowInsecure     bool     `koanf:"allow_insecure"`
	SocksAddress      string   `koanf:"socks_address"`
	TunEnabled        bool     `koanf:"tun_enabled"`
	TunName           string   `koanf:"tun_name"`
	TunMTU            int      `koanf:"tun_mtu"`
	TunAddr           string   `koanf:"tun_addr"`
	TunMode           string   `koanf:"tun_mode"`
	RouteTable        string   `koanf:"route_table"`
	PolicyPriority    int      `koanf:"policy_priority"`
	DNSServers        []string `koanf:"dns_servers"`
	FullTunnelVerbose bool     `koanf:"full_tunnel_verbose"`
	FullTunnelTag     string   `koanf:"full_tunnel_tag"`
}

// XrayAssetsConfig holds managed xray-core .dat asset settings.
type XrayAssetsConfig struct {
	StaleAfter string            `koanf:"stale_after" json:"stale_after,omitempty"`
	Files      []XrayAssetConfig `koanf:"files" json:"files,omitempty"`
}

// XrayAssetConfig describes one managed xray-core .dat asset.
type XrayAssetConfig struct {
	Name       string `koanf:"name" json:"name"`
	URL        string `koanf:"url,omitempty" json:"url,omitempty"`
	StaleAfter string `koanf:"stale_after,omitempty" json:"stale_after,omitempty"`
}

// Options control configuration loading behaviour.
type Options struct {
	// Path points to an explicit configuration file. When empty, the loader
	// searches defaultCandidates and loads the first match.
	Path string
	// EnvPrefix allows overriding the environment variable prefix (default XP2P_).
	EnvPrefix string
	// Overrides contains final in-memory values applied after all other sources.
	Overrides map[string]any
	// AllowInvalid allows ignoring configuration parse errors.
	AllowInvalid bool
}
