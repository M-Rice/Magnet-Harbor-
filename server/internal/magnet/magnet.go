package magnet

import (
	"encoding/base32"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
)

var (
	ErrNotMagnet   = errors.New("只接受 magnet 链接")
	ErrMissingXT   = errors.New("缺少 xt=urn:btih")
	ErrInvalidHash = errors.New("info hash 必须为 40 位 hex 或 32 位 Base32")
)

type Magnet struct {
	InfoHash    string   `json:"infoHash"`
	DisplayName string   `json:"displayName"`
	Trackers    []string `json:"trackers"`
	Raw         string   `json:"raw"`
}

// Parse normalizes v1 magnets and discards external metadata/webseed parameters.
func Parse(input string) (*Magnet, error) {
	if len(input) > 16384 {
		return nil, fmt.Errorf("链接过长")
	}
	u, e := url.Parse(strings.TrimSpace(input))
	if e != nil || !strings.EqualFold(u.Scheme, "magnet") || u.Host != "" || u.Opaque != "" || u.Path != "" {
		return nil, ErrNotMagnet
	}
	q, e := url.ParseQuery(u.RawQuery)
	if e != nil {
		return nil, fmt.Errorf("URL 编码无效")
	}
	values := url.Values{}
	for k, v := range q {
		key := strings.ToLower(k)
		values[key] = append(values[key], v...)
	}
	hash, e := hashValues(values["xt"])
	if e != nil {
		return nil, e
	}
	name := []rune(values.Get("dn"))
	if len(name) > 255 {
		name = name[:255]
	}
	m := &Magnet{InfoHash: hash, DisplayName: string(name), Trackers: trackers(values["tr"])}
	canonical := url.Values{"xt": {"urn:btih:" + hash}}
	if m.DisplayName != "" {
		canonical.Set("dn", m.DisplayName)
	}
	for _, tr := range m.Trackers {
		canonical.Add("tr", tr)
	}
	m.Raw = "magnet:?" + canonical.Encode()
	return m, nil
}
func hashValues(values []string) (string, error) {
	hash := ""
	v2 := false
	for _, xt := range values {
		if strings.HasPrefix(strings.ToLower(xt), "urn:btmh:") {
			v2 = true
		}
		if !strings.HasPrefix(strings.ToLower(xt), "urn:btih:") {
			continue
		}
		normalized, e := normalize(xt[9:])
		if e != nil {
			return "", e
		}
		if hash != "" && hash != normalized {
			return "", fmt.Errorf("链接含冲突的 info hash")
		}
		hash = normalized
	}
	if hash != "" {
		return hash, nil
	}
	if v2 {
		return "", fmt.Errorf("第一期暂不支持纯 BitTorrent v2 链接")
	}
	return "", ErrMissingXT
}
func trackers(values []string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, tr := range values {
		if len(out) >= 50 {
			break
		}
		if ValidateTracker(tr) != nil || seen[tr] {
			continue
		}
		seen[tr] = true
		out = append(out, tr)
	}
	return out
}
func normalize(s string) (string, error) {
	var b []byte
	var e error
	switch len(s) {
	case 40:
		b, e = hex.DecodeString(s)
	case 32:
		b, e = base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(strings.ToUpper(s))
	default:
		return "", ErrInvalidHash
	}
	if e != nil || len(b) != 20 {
		return "", ErrInvalidHash
	}
	return hex.EncodeToString(b), nil
}

// ValidateTracker rejects malformed trackers and local literal destinations.
func ValidateTracker(raw string) error {
	u, e := url.Parse(raw)
	if e != nil || u.User != nil || u.Hostname() == "" {
		return fmt.Errorf("tracker 无效")
	}
	switch u.Scheme {
	case "http", "https", "udp", "wss":
	default:
		return fmt.Errorf("tracker 协议无效")
	}
	h := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	if h == "localhost" || strings.HasSuffix(h, ".local") {
		return fmt.Errorf("不允许本地 tracker")
	}
	if ip := net.ParseIP(h); ip != nil && !PublicIP(ip) {
		return fmt.Errorf("不允许本地 tracker")
	}
	return nil
}

// PublicIP excludes local, private, multicast and documentation ranges.
func PublicIP(ip net.IP) bool {
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsUnspecified() {
		return false
	}
	for _, raw := range []string{"100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "2001:db8::/32"} {
		_, cidr, _ := net.ParseCIDR(raw)
		if cidr.Contains(ip) {
			return false
		}
	}
	return true
}
