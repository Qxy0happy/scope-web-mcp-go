package web

import (
	"fmt"
	"net"
	"net/url"
	"strings"
)

// CIDR-based blocklists, matching the Python original.
var (
	blockedIPNetworks = mustParseCIDRs([]string{
		"0.0.0.0/8",
		"127.0.0.0/8",
		"10.0.0.0/8",
		"100.64.0.0/10",
		"172.16.0.0/12",
		"192.168.0.0/16",
		"198.18.0.0/15",
		"169.254.0.0/16",
		"224.0.0.0/4",
		"240.0.0.0/4",
		"::/128",
		"::1/128",
		"fc00::/7",
		"fe80::/10",
	})
	trustedProxyNetworks = mustParseCIDRs([]string{
		"198.18.0.0/15",
	})
)

func mustParseCIDRs(strs []string) []*net.IPNet {
	out := make([]*net.IPNet, 0, len(strs))
	for _, s := range strs {
		_, cidr, err := net.ParseCIDR(s)
		if err != nil {
			panic("bad CIDR: " + s)
		}
		out = append(out, cidr)
	}
	return out
}

// FetchSafetyError is returned when a URL is blocked by network policy.
type FetchSafetyError struct{ Msg string }

func (e *FetchSafetyError) Error() string { return e.Msg }

// NetworkPolicyDecision holds the result of a network policy evaluation.
type NetworkPolicyDecision struct {
	Allowed              bool     `json:"allowed"`
	URL                  string   `json:"url"`
	Scheme               string   `json:"scheme"`
	Hostname             string   `json:"hostname"`
	AllowPrivateNetworks bool     `json:"allow_private_networks"`
	ResolveDNS           bool     `json:"resolve_dns"`
	ResolvedIPs          []string `json:"resolved_ips"`
	BlockedIPs           []string `json:"blocked_ips"`
	TrustedProxy         bool     `json:"trusted_proxy"`
	TrustedProxyDomains  []string `json:"trusted_proxy_domains"`
	TrustTunFakeIPDNS    bool     `json:"trust_tun_fake_ip_dns"`
	Reason               string   `json:"reason"`
	DNSError             string   `json:"dns_error,omitempty"`
}

// isPrivateHost checks if a hostname or IP literal is in a blocked private range.
func isPrivateHost(host string) bool {
	normalized := strings.Trim(strings.ToLower(strings.TrimSpace(host)), "[]")
	normalized = strings.TrimRight(normalized, ".")
	if normalized == "" {
		return false
	}
	if normalized == "localhost" || strings.HasSuffix(normalized, ".localhost") {
		return true
	}
	ip := net.ParseIP(normalized)
	if ip == nil {
		return false
	}
	if v4 := ip.To4(); v4 != nil {
		ip = v4
	}
	for _, cidr := range blockedIPNetworks {
		if cidr.Contains(ip) {
			return true
		}
	}
	return false
}

// resolvedPrivateHosts resolves a hostname and returns any private IPs found.
func resolvedPrivateHosts(host string) []string {
	ips, err := net.LookupHost(host)
	if err != nil {
		return nil
	}
	var private []string
	for _, ip := range ips {
		if isPrivateHost(ip) {
			private = append(private, ip)
		}
	}
	return private
}

// resolvedPolicyHosts resolves a hostname and returns all IPs.
func resolvedPolicyHosts(hostname string) ([]string, string) {
	ips, err := net.LookupHost(hostname)
	if err != nil {
		return nil, fmt.Sprintf("DNS error: %v", err)
	}
	return ips, ""
}

// isTrustedProxyIP checks if an IP belongs to the trusted proxy range (198.18.0.0/15).
func isTrustedProxyIP(ipStr string) bool {
	ip := net.ParseIP(ipStr)
	if ip == nil {
		return false
	}
	if v4 := ip.To4(); v4 != nil {
		ip = v4
	}
	for _, cidr := range trustedProxyNetworks {
		if cidr.Contains(ip) {
			return true
		}
	}
	return false
}

// isIPLiteral checks if a hostname is a raw IP address.
func isIPLiteral(hostname string) bool {
	normalized := strings.Trim(strings.ToLower(strings.TrimSpace(hostname)), "[]")
	normalized = strings.TrimRight(normalized, ".")
	return net.ParseIP(normalized) != nil
}

// canAllowTrustedProxyResolution checks if the hostname resolves only to trusted proxy IPs.
func canAllowTrustedProxyResolution(hostname string, privateIPs []string, trustedProxyDomains []string) bool {
	if len(trustedProxyDomains) == 0 || len(privateIPs) == 0 {
		return false
	}
	if !domainMatches(hostname, trustedProxyDomains) {
		return false
	}
	for _, ip := range privateIPs {
		if !isTrustedProxyIP(ip) {
			return false
		}
	}
	return true
}

// canAllowTunFakeIPDNS checks for tunnel/ VPN fake IP scenarios.
func canAllowTunFakeIPDNS(hostname string, privateIPs []string, trustTunFakeIPDNS bool) bool {
	if !trustTunFakeIPDNS || len(privateIPs) == 0 || isIPLiteral(hostname) {
		return false
	}
	for _, ip := range privateIPs {
		if !isTrustedProxyIP(ip) {
			return false
		}
	}
	return true
}

// domainMatches checks if a hostname matches any of the given domain patterns.
func domainMatches(hostname string, domains []string) bool {
	hostname = strings.TrimRight(strings.ToLower(hostname), ".")
	for _, d := range domains {
		d = strings.TrimRight(strings.ToLower(d), ".")
		if hostname == d || strings.HasSuffix(hostname, "."+d) {
			return true
		}
	}
	return false
}

// EvaluateNetworkPolicy evaluates whether a URL is safe to fetch.
func EvaluateNetworkPolicy(rawURL string, allowPrivateNetworks bool, resolveDNS bool, trustedProxyDomains []string, trustTunFakeIPDNS bool) NetworkPolicyDecision {
	rawURL = strings.TrimSpace(rawURL)
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return NetworkPolicyDecision{URL: rawURL, Reason: "invalid_url"}
	}

	dec := NetworkPolicyDecision{
		URL:                  rawURL,
		Scheme:               parsed.Scheme,
		Hostname:             parsed.Hostname(),
		AllowPrivateNetworks: allowPrivateNetworks,
		ResolveDNS:           resolveDNS,
		TrustedProxyDomains:  trustedProxyDomains,
		TrustTunFakeIPDNS:    trustTunFakeIPDNS,
	}

	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		dec.Reason = "unsupported_scheme"
		return dec
	}
	hostname := parsed.Hostname()
	if hostname == "" {
		dec.Reason = "missing_host"
		return dec
	}
	if !allowPrivateNetworks && isPrivateHost(hostname) {
		dec.BlockedIPs = []string{hostname}
		dec.Reason = "restricted_host"
		return dec
	}
	if resolveDNS {
		resolved, dnsErr := resolvedPolicyHosts(hostname)
		dec.ResolvedIPs = resolved
		if dnsErr != "" {
			dec.DNSError = dnsErr
		}
		var blocked []string
		for _, ip := range resolved {
			if isPrivateHost(ip) {
				blocked = append(blocked, ip)
			}
		}
		dec.BlockedIPs = blocked
		if len(blocked) > 0 && !allowPrivateNetworks {
			if canAllowTunFakeIPDNS(hostname, blocked, trustTunFakeIPDNS) {
				dec.Allowed = true
				dec.TrustedProxy = true
				dec.Reason = "trusted_tun_fake_ip_dns"
				return dec
			}
			if canAllowTrustedProxyResolution(hostname, blocked, trustedProxyDomains) {
				dec.Allowed = true
				dec.TrustedProxy = true
				dec.Reason = "trusted_proxy"
				return dec
			}
			dec.Reason = "restricted_dns"
			return dec
		}
	}
	dec.Allowed = true
	dec.Reason = "allowed"
	return dec
}

// ValidateFetchURL checks if a URL is safe and returns it, or an error.
func ValidateFetchURL(rawURL string, allowPrivateNetworks bool, resolveDNS bool, trustedProxyDomains []string, trustTunFakeIPDNS bool) (string, error) {
	// First pass: syntactic validation without DNS
	dec := EvaluateNetworkPolicy(rawURL, allowPrivateNetworks, false, trustedProxyDomains, trustTunFakeIPDNS)
	if !dec.Allowed {
		return "", &FetchSafetyError{Msg: networkPolicyErrorMessage(dec)}
	}
	// Second pass: DNS resolution
	if resolveDNS {
		hostname := dec.Hostname
		privateIPs := resolvedPrivateHosts(hostname)
		if len(privateIPs) > 0 && !allowPrivateNetworks {
			if canAllowTunFakeIPDNS(hostname, privateIPs, trustTunFakeIPDNS) {
				return rawURL, nil
			}
			if canAllowTrustedProxyResolution(hostname, privateIPs, trustedProxyDomains) {
				return rawURL, nil
			}
			return "", &FetchSafetyError{
				Msg: fmt.Sprintf("域名解析到受限地址，已阻止抓取: %s", strings.Join(privateIPs, ", ")),
			}
		}
	}
	return rawURL, nil
}

// BuildFetchTarget resolves a URL into a FetchTarget with connection details.
func BuildFetchTarget(rawURL string, allowPrivateNetworks bool, trustedProxyDomains []string, trustTunFakeIPDNS bool) (*FetchTarget, error) {
	safeURL, err := ValidateFetchURL(rawURL, allowPrivateNetworks, true, trustedProxyDomains, trustTunFakeIPDNS)
	if err != nil {
		return nil, err
	}
	parsed, err := url.Parse(safeURL)
	if err != nil {
		return nil, err
	}
	hostname := parsed.Hostname()
	port := defaultPort(parsed.Scheme)
	if p := parsed.Port(); p != "" {
		port = p
	}
	// Resolve all IPs
	resolved, dnsErr := resolvedPolicyHosts(hostname)
	if dnsErr != "" {
		return nil, &FetchSafetyError{Msg: "域名解析失败: " + dnsErr}
	}
	// Pick first allowed IP as connect host
	var connectHost string
	for _, ip := range resolved {
		if allowPrivateNetworks || !isPrivateHost(ip) ||
			canAllowTunFakeIPDNS(hostname, []string{ip}, trustTunFakeIPDNS) ||
			canAllowTrustedProxyResolution(hostname, []string{ip}, trustedProxyDomains) {
			connectHost = ip
			break
		}
	}
	if connectHost == "" {
		return nil, &FetchSafetyError{Msg: "域名没有解析到允许抓取的地址"}
	}
	connectURL := safeURL // In simple case connect_url = original URL
	_ = connectURL

	// Build connect URL with IP literal
	connectHostFormatted := connectHost
	if strings.Contains(connectHost, ":") {
		connectHostFormatted = "[" + connectHost + "]"
	}
	connectURL = fmt.Sprintf("%s://%s%s", parsed.Scheme, connectHostFormatted+maybePort(port, parsed.Scheme), parsed.RequestURI())

	return &FetchTarget{
		URL:           safeURL,
		ConnectURL:    connectURL,
		ConnectHost:   connectHost,
		Hostname:      hostname,
		HostHeader:    hostHeader(hostname, port, parsed.Scheme),
		RequestTarget: requestTarget(parsed),
	}, nil
}

func defaultPort(scheme string) string {
	if scheme == "https" {
		return "443"
	}
	return "80"
}

func hostHeader(hostname, port, scheme string) string {
	if port == defaultPort(scheme) {
		return hostname
	}
	return hostname + ":" + port
}

func maybePort(port, scheme string) string {
	if port == defaultPort(scheme) {
		return ""
	}
	return ":" + port
}

func requestTarget(u *url.URL) string {
	path := u.Path
	if path == "" {
		path = "/"
	}
	if u.RawQuery != "" {
		return path + "?" + u.RawQuery
	}
	return path
}

// NetworkPolicyErrorMessage returns a Chinese error message for a decision.
func networkPolicyErrorMessage(dec NetworkPolicyDecision) string {
	switch dec.Reason {
	case "unsupported_scheme":
		return "仅允许抓取 http/https URL"
	case "missing_host":
		return "URL 缺少主机名"
	case "restricted_host":
		return "默认禁止抓取本机、内网、链路本地或云 metadata 地址"
	case "restricted_dns":
		blocked := strings.Join(dec.BlockedIPs, ", ")
		return fmt.Sprintf("域名解析到受限地址，已阻止抓取: %s", blocked)
	default:
		return "URL 被网络策略阻止"
	}
}
