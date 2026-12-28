package xrayapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"

	commonnet "github.com/NlightN22/xray-p2p/go/internal/xrayapi/proto/gen/commonnet"
	routerconfig "github.com/NlightN22/xray-p2p/go/internal/xrayapi/proto/gen/routerconfig"
)

// The parsers below follow Xray's JSON rule syntax. Anything they do not
// understand is an error: a silently dropped condition would widen the rule.

type ipRule struct {
	cidr       *routerconfig.CIDR
	file, code string
	reverse    bool
}

type siteRule struct{ file, code, attrs string }

// ruleStrings follows Xray's StringList: a string is split by commas, array items
// are taken as they are and nothing is trimmed. Empty or padded values are
// rejected, because Xray and a lenient reading would match differently.
func ruleStrings(rule map[string]any, key string) ([]string, error) {
	var values []string
	switch value := rule[key].(type) {
	case nil:
		return nil, nil
	case string:
		values = strings.Split(value, ",")
	case []string:
		values = value
	case []any:
		for _, item := range value {
			text, ok := item.(string)
			if !ok {
				return nil, fmt.Errorf("routing %s must contain strings", key)
			}
			values = append(values, text)
		}
	default:
		return nil, fmt.Errorf("unsupported routing %s value", key)
	}
	if len(values) == 0 {
		return nil, fmt.Errorf("routing %s is empty", key)
	}
	for _, value := range values {
		if value == "" || value != strings.TrimSpace(value) {
			return nil, fmt.Errorf("routing %s has an empty or padded value", key)
		}
	}
	return values, nil
}

func parseRuleDomains(values []string) ([]*routerconfig.Domain, []siteRule, error) {
	var domains []*routerconfig.Domain
	var sites []siteRule
	for _, value := range values {
		if reference, ok := cutGeoPrefix(value, "geosite:", "geosite.dat", "ext:", "ext-domain:", "ext-site:"); ok {
			file, rest, found := strings.Cut(reference, ":")
			code, attrs, _ := strings.Cut(rest, "@")
			if !found || file == "" || code == "" || strings.HasSuffix(rest, "@") || strings.Contains(rest, "@@") {
				return nil, nil, fmt.Errorf("invalid routing domain %q", value)
			}
			sites = append(sites, siteRule{file: file, code: strings.ToUpper(code), attrs: strings.ToLower(attrs)})
			continue
		}
		domain := &routerconfig.Domain{Type: routerconfig.Domain_Plain, Value: value}
		prefix, rest, _ := strings.Cut(value, ":")
		switch prefix {
		case "full":
			domain.Type, domain.Value = routerconfig.Domain_Full, rest
		case "domain":
			domain.Type, domain.Value = routerconfig.Domain_Domain, rest
		case "regexp":
			domain.Type, domain.Value = routerconfig.Domain_Regex, rest
		case "keyword":
			domain.Value = rest
		case "dotless":
			return nil, nil, fmt.Errorf("unsupported routing domain %q", value)
		}
		if domain.Value == "" {
			return nil, nil, errors.New("routing domain value is empty")
		}
		domains = append(domains, domain)
	}
	return domains, sites, nil
}

func parseRuleIPs(values []string) ([]ipRule, error) {
	result := make([]ipRule, 0, len(values))
	for _, value := range values {
		var rule ipRule
		text := value
		for strings.HasPrefix(text, "!") {
			text, rule.reverse = text[1:], !rule.reverse
		}
		if reference, ok := cutGeoPrefix(text, "geoip:", "geoip.dat", "ext:", "ext-ip:"); ok {
			file, code, found := strings.Cut(reference, ":")
			for strings.HasPrefix(code, "!") {
				code, rule.reverse = code[1:], !rule.reverse
			}
			if !found || file == "" || code == "" {
				return nil, fmt.Errorf("invalid routing ip %q", value)
			}
			rule.file, rule.code = file, strings.ToUpper(code)
		} else {
			cidr, err := parseRuleCIDR(text)
			if err != nil {
				return nil, fmt.Errorf("invalid routing ip %q", value)
			}
			rule.cidr = cidr
		}
		result = append(result, rule)
	}
	return result, nil
}

func cutGeoPrefix(value, short, file string, long ...string) (string, bool) {
	if rest, ok := strings.CutPrefix(value, short); ok {
		return file + ":" + rest, true
	}
	for _, prefix := range long {
		if rest, ok := strings.CutPrefix(value, prefix); ok {
			return rest, true
		}
	}
	return "", false
}

func parseRuleCIDR(value string) (*routerconfig.CIDR, error) {
	if ip, network, err := net.ParseCIDR(value); err == nil {
		ones, _ := network.Mask.Size()
		return &routerconfig.CIDR{Ip: ipBytes(ip), Prefix: uint32(ones)}, nil
	}
	ip := net.ParseIP(value)
	if ip == nil {
		return nil, errors.New("not an IP or CIDR")
	}
	return &routerconfig.CIDR{Ip: ipBytes(ip), Prefix: uint32(len(ipBytes(ip)) * 8)}, nil
}

func parsePortList(raw any) (*commonnet.PortList, error) {
	var text string
	switch value := raw.(type) {
	case nil:
		return nil, nil
	case string:
		text = value
	case float64:
		text = strconv.FormatFloat(value, 'f', -1, 64)
	case int:
		text = strconv.Itoa(value)
	case json.Number:
		text = value.String()
	default:
		return nil, errors.New("unsupported routing port value")
	}
	var ranges []*commonnet.PortRange
	for _, part := range strings.Split(text, ",") {
		if strings.TrimSpace(part) == "" {
			continue
		}
		from, to, err := parsePortRange(part)
		if err != nil {
			return nil, err
		}
		ranges = append(ranges, &commonnet.PortRange{From: from, To: to})
	}
	if len(ranges) == 0 {
		return nil, errors.New("routing port list is empty")
	}
	return &commonnet.PortList{Range: ranges}, nil
}
