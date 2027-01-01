package main

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/xtls/xray-core/infra/conf/serial"
)

func TestSniffingOverridesPoisonedDestination(t *testing.T) {
	c := defaultServerConfig()
	c.Protocol = "freedom"
	c.Address = "example.com"
	g := defaultGlobalConfig()
	data, err := c.buildJSON(&g)
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		Inbounds []struct {
			Protocol string         `json:"protocol"`
			Sniffing map[string]any `json:"sniffing"`
		} `json:"inbounds"`
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		t.Fatal(err)
	}
	var sniff map[string]any
	for _, in := range cfg.Inbounds {
		if in.Protocol == "mixed" {
			sniff = in.Sniffing
			break
		}
	}
	if sniff == nil {
		t.Fatal("mixed inbound has no sniffing")
	}
	if sniff["metadataOnly"] != false || sniff["routeOnly"] != false {
		t.Fatalf("sniffing = %v, want payload sniffing that replaces the destination", sniff)
	}
}

func TestRoutingPrivateAndLocalRules(t *testing.T) {
	c := defaultServerConfig()
	c.Protocol = "freedom"
	c.Address = "example.com"
	g := defaultGlobalConfig()
	data, err := c.buildJSON(&g)
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		Routing struct {
			Rules []struct {
				IP     []string `json:"ip"`
				Domain []string `json:"domain"`
			} `json:"rules"`
		} `json:"routing"`
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		t.Fatal(err)
	}
	if len(cfg.Routing.Rules) < 2 {
		t.Fatalf("got %d rules, want at least 2", len(cfg.Routing.Rules))
	}
	if !reflect.DeepEqual(cfg.Routing.Rules[0].IP, privateSpecialCIDRs) {
		t.Errorf("private rule = %v", cfg.Routing.Rules[0].IP)
	}
	if !reflect.DeepEqual(cfg.Routing.Rules[1].Domain, localDomainRules) {
		t.Errorf("local domain rule = %v", cfg.Routing.Rules[1].Domain)
	}
	for _, want := range []string{"100.64.0.0/10", "198.18.0.0/15", "fc00::/7", "ff00::/8"} {
		if !strings.Contains(strings.Join(cfg.Routing.Rules[0].IP, " "), want) {
			t.Errorf("private rule misses %s", want)
		}
	}
	for _, want := range []string{"domain:local", "domain:home.arpa", "domain:router.asus.com", "dotless:"} {
		if !strings.Contains(strings.Join(cfg.Routing.Rules[1].Domain, " "), want) {
			t.Errorf("local domain rule misses %s", want)
		}
	}
}

func TestDNSPresets(t *testing.T) {
	tests := []struct {
		preset string
		custom string
		want   []string
	}{
		{dnsPresetOff, "", nil},
		{dnsPresetSystem, "", nil},
		{dnsPresetAli, "", []string{"223.5.5.5", "223.6.6.6"}},
		{dnsPresetAliDoH, "", []string{"https://dns.alidns.com/dns-query"}},
		{dnsPresetCloudflare, "", []string{"1.1.1.1", "1.0.0.1"}},
		{dnsPresetCFDoH, "", []string{"https://cloudflare-dns.com/dns-query"}},
		{dnsPresetCustom, "9.9.9.9, https://dns.quad9.net/dns-query", []string{"9.9.9.9", "https://dns.quad9.net/dns-query"}},
		{dnsPresetCustom, "", nil},
	}
	for _, tc := range tests {
		g := defaultGlobalConfig()
		g.DNSPreset, g.DNSCustom = tc.preset, tc.custom
		if got := dnsServersFor(&g); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("dnsServersFor(%s, %q) = %v, want %v", tc.preset, tc.custom, got, tc.want)
		}
	}
}

func TestBuildJSONDNS(t *testing.T) {
	c := defaultServerConfig()
	c.Protocol = "freedom"
	c.Address = "example.com"

	g := defaultGlobalConfig()
	data, err := c.buildJSON(&g)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), `"dns"`) {
		t.Error("unused DNS should not add a dns section")
	}

	g.DNSPreset = dnsPresetSystem
	data, err = c.buildJSON(&g)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), `"dns"`) {
		t.Error("system DNS should not add a dns section")
	}

	g.DNSPreset = dnsPresetAliDoH
	data, err = c.buildJSON(&g)
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		DNS struct {
			Servers []struct {
				Address      string `json:"address"`
				SkipFallback bool   `json:"skipFallback"`
			} `json:"servers"`
		} `json:"dns"`
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		t.Fatal(err)
	}
	if len(cfg.DNS.Servers) != 2 {
		t.Fatalf("got %d DNS servers, want 2", len(cfg.DNS.Servers))
	}
	if cfg.DNS.Servers[0].Address != "localhost" || !cfg.DNS.Servers[0].SkipFallback {
		t.Errorf("local DNS server = %+v", cfg.DNS.Servers[0])
	}
	if cfg.DNS.Servers[1].Address != "https://dns.alidns.com/dns-query" {
		t.Errorf("upstream = %q", cfg.DNS.Servers[1].Address)
	}
}

func TestMigrateDNSSettings(t *testing.T) {
	oldAsIs := globalConfig{DNSPreset: dnsPresetCFDoH, DomainStrategy: dsAsIs}
	migrateDNSSettings(&oldAsIs)
	if oldAsIs.DNSPreset != dnsPresetOff || oldAsIs.DomainStrategy != dsAsIs {
		t.Fatalf("old AsIs config = %+v", oldAsIs)
	}
	oldOn := globalConfig{DNSPreset: dnsPresetCloudflare, DomainStrategy: dsIPIfNonMatch}
	migrateDNSSettings(&oldOn)
	if oldOn.DNSPreset != dnsPresetCloudflare || oldOn.DomainStrategy != dsIPIfNonMatch {
		t.Fatalf("old IPIfNonMatch config = %+v", oldOn)
	}
}

func TestSystemDNSApplicable(t *testing.T) {
	g := defaultGlobalConfig()
	if systemDNSApplicable(&g) {
		t.Fatal("unused DNS cannot change the system resolver")
	}
	g.DNSPreset = dnsPresetCloudflare
	if !systemDNSApplicable(&g) {
		t.Fatal("plain Cloudflare DNS should be writable")
	}
	g.DNSPreset = dnsPresetCFDoH
	if systemDNSApplicable(&g) {
		t.Fatal("DoH cannot be written as system DNS")
	}
	g.DNSPreset = dnsPresetCustom
	g.DNSCustom = "9.9.9.9, https://dns.quad9.net/dns-query"
	got := plainDNSServers(&g)
	if len(got) != 1 || got[0] != "9.9.9.9" {
		t.Fatalf("plain servers = %v", got)
	}
}

func TestSplitDNSServers(t *testing.T) {
	got := splitDNSServers(" 223.5.5.5,https://dns.alidns.com/dns-query; 1.1.1.1\n")
	want := []string{"223.5.5.5", "https://dns.alidns.com/dns-query", "1.1.1.1"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("splitDNSServers = %v, want %v", got, want)
	}
}

func TestDNSConfigAcceptedByCore(t *testing.T) {
	c := defaultServerConfig()
	c.Protocol = "freedom"
	c.Address = "example.com"
	for _, preset := range []string{dnsPresetAli, dnsPresetAliDoH, dnsPresetCloudflare, dnsPresetCFDoH} {
		g := defaultGlobalConfig()
		g.DNSPreset = preset
		data, err := c.buildJSON(&g)
		if err != nil {
			t.Fatalf("%s: %v", preset, err)
		}
		pb, err := serial.DecodeJSONConfig(strings.NewReader(string(data)))
		if err != nil {
			t.Fatalf("%s: %v", preset, err)
		}
		if _, err := pb.Build(); err != nil {
			t.Fatalf("%s: %v", preset, err)
		}
	}
}
