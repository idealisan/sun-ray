package main

import (
	"net"
	"strings"
	"unicode"
)

const (
	dnsPresetOff        = "off"
	dnsPresetSystem     = "system"
	dnsPresetAli        = "ali"
	dnsPresetAliDoH     = "ali-doh"
	dnsPresetCloudflare = "cf"
	dnsPresetCFDoH      = "cf-doh"
	dnsPresetCustom     = "custom"
)

var dnsPresetValues = []string{
	dnsPresetOff, dnsPresetSystem, dnsPresetAli, dnsPresetAliDoH,
	dnsPresetCloudflare, dnsPresetCFDoH, dnsPresetCustom,
}

var dnsPresetLabels = []string{
	"不设置 DNS",
	"系统默认",
	"阿里 DNS（223.5.5.5 / 223.6.6.6）",
	"阿里加密 DNS（DoH）",
	"Cloudflare DNS（1.1.1.1 / 1.0.0.1）",
	"Cloudflare 加密 DNS（DoH）",
	"自定义",
}

// dnsEnabled reports whether routing should resolve names the domain
// rules missed. "不设置 DNS" leaves those names as they are.
func dnsEnabled(g *globalConfig) bool {
	return g != nil && g.DNSPreset != "" && g.DNSPreset != dnsPresetOff
}

// applyDNSPreset writes the routing strategy that belongs to the chosen
// DNS preset, so the dropped "解析列表外的域名" checkbox cannot drift.
func applyDNSPreset(g *globalConfig) {
	if g == nil {
		return
	}
	if dnsEnabled(g) {
		g.DomainStrategy = dsIPIfNonMatch
		return
	}
	g.DNSPreset = dnsPresetOff
	g.DomainStrategy = dsAsIs
}

// migrateDNSSettings maps older configs onto the DNS preset list. A
// config that never turned on "解析列表外的域名" keeps DNS unused.
func migrateDNSSettings(g *globalConfig) {
	if g == nil {
		return
	}
	if g.DNSPreset == dnsPresetOff {
		g.DomainStrategy = dsAsIs
		return
	}
	if strings.EqualFold(strings.TrimSpace(g.DomainStrategy), dsIPIfNonMatch) {
		if g.DNSPreset == "" {
			g.DNSPreset = dnsPresetSystem
		}
		g.DomainStrategy = dsIPIfNonMatch
		return
	}
	g.DNSPreset = dnsPresetOff
	g.DomainStrategy = dsAsIs
}

// dnsServersFor returns the upstream servers of the chosen preset. An empty
// result means the system resolver is used as-is, or DNS is unused.
func dnsServersFor(g *globalConfig) []string {
	switch g.DNSPreset {
	case dnsPresetAli:
		return []string{"223.5.5.5", "223.6.6.6"}
	case dnsPresetAliDoH:
		return []string{"https://dns.alidns.com/dns-query"}
	case dnsPresetCloudflare:
		return []string{"1.1.1.1", "1.0.0.1"}
	case dnsPresetCFDoH:
		return []string{"https://cloudflare-dns.com/dns-query"}
	case dnsPresetCustom:
		return splitDNSServers(g.DNSCustom)
	default:
		return nil
	}
}

// plainDNSServers returns the ordinary IP resolvers of the preset. DoH
// URLs cannot be written into the system DNS settings.
func plainDNSServers(g *globalConfig) []string {
	var out []string
	for _, addr := range dnsServersFor(g) {
		if ip := net.ParseIP(addr); ip != nil {
			out = append(out, ip.String())
		}
	}
	return out
}

// systemDNSApplicable reports whether the preset can be copied onto the
// system resolver: DNS must be in use, and at least one plain IP is needed.
func systemDNSApplicable(g *globalConfig) bool {
	return dnsEnabled(g) && len(plainDNSServers(g)) > 0
}

func splitDNSServers(raw string) []string {
	fields := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ';' || unicode.IsSpace(r)
	})
	if len(fields) == 0 {
		return nil
	}
	servers := make([]string, 0, len(fields))
	for _, field := range fields {
		if field = strings.TrimSpace(field); field != "" {
			servers = append(servers, field)
		}
	}
	return servers
}

// buildDNSConfig builds the xray dns section. A localhost server is kept for
// local names with skipFallback, so public queries only use the selected
// upstream while .local/.lan/dotless names still resolve locally.
func buildDNSConfig(g *globalConfig) map[string]any {
	if !dnsEnabled(g) {
		return nil
	}
	servers := dnsServersFor(g)
	if len(servers) == 0 {
		return nil
	}
	list := []any{map[string]any{"address": "localhost", "skipFallback": true}}
	for _, addr := range servers {
		list = append(list, map[string]any{"address": addr})
	}
	return map[string]any{"servers": list, "queryStrategy": "UseIP"}
}
