//go:build darwin

package main

import (
	"reflect"
	"testing"
)

func TestSamePACURL(t *testing.T) {
	base := "http://127.0.0.1:10809/pac"
	if !samePACURL(base+"?t=1", base+"?t=2") {
		t.Error("the token should not matter")
	}
	if samePACURL(base, "http://127.0.0.1:10810/pac") {
		t.Error("another port is another server")
	}
	if samePACURL("", base) {
		t.Error("an empty URL matches nothing")
	}
}

// Switching from PAC to the system proxy has to turn PAC off first, then
// enable both HTTP and HTTPS. The old HTTPS flag was not a networksetup
// command, so HTTPS stayed off and PAC kept winning.
func TestDarwinProxySetupManualTurnsPACOff(t *testing.T) {
	got := darwinProxySetup(proxyModeManual, "Wi-Fi", "127.0.0.1", "10808", "")
	if len(got) < 4 {
		t.Fatalf("manual setup = %v", got)
	}
	if !reflect.DeepEqual(got[0], []string{"-setautoproxystate", "Wi-Fi", "off"}) {
		t.Errorf("first command = %v, want PAC turned off", got[0])
	}
	if !reflect.DeepEqual(got[1], []string{"-setproxyautodiscovery", "Wi-Fi", "off"}) {
		t.Errorf("WPAD command = %v, want autodiscovery off", got[1])
	}
	if !reflect.DeepEqual(got[2], []string{"-setwebproxy", "Wi-Fi", "127.0.0.1", "10808"}) {
		t.Errorf("HTTP proxy command = %v", got[2])
	}
	if !reflect.DeepEqual(got[3], []string{"-setsecurewebproxy", "Wi-Fi", "127.0.0.1", "10808"}) {
		t.Errorf("HTTPS proxy command = %v", got[3])
	}
	if !reflect.DeepEqual(got[4], []string{"-setsocksfirewallproxy", "Wi-Fi", "127.0.0.1", "10808"}) {
		t.Errorf("SOCKS proxy command = %v", got[4])
	}
	for _, cmd := range got {
		if cmd[0] == "-setsecureproxy" || cmd[0] == "-setsecureproxystate" {
			t.Errorf("invalid networksetup flag %q", cmd[0])
		}
		if cmd[0] == "-setautoproxystate" && cmd[len(cmd)-1] == "on" {
			t.Error("manual mode left PAC on")
		}
	}
}

// Switching from the system proxy to PAC has to disable the leftover
// HTTP and HTTPS proxies; otherwise a later switch back is not the only
// leftover, and the two modes fight.
func TestDarwinProxySetupPACTurnsManualOff(t *testing.T) {
	got := darwinProxySetup(proxyModePAC, "Wi-Fi", "", "", "http://127.0.0.1:10809/pac")
	wantHead := [][]string{
		{"-setwebproxystate", "Wi-Fi", "off"},
		{"-setsecurewebproxystate", "Wi-Fi", "off"},
		{"-setsocksfirewallproxystate", "Wi-Fi", "off"},
		{"-setproxyautodiscovery", "Wi-Fi", "off"},
		{"-setautoproxyurl", "Wi-Fi", "http://127.0.0.1:10809/pac"},
		{"-setautoproxystate", "Wi-Fi", "on"},
	}
	if !reflect.DeepEqual(got, wantHead) {
		t.Errorf("PAC setup = %v, want %v", got, wantHead)
	}
}

func TestDarwinProxyClearUsesSecureWebFlags(t *testing.T) {
	got := darwinProxyClear("Wi-Fi")
	want := [][]string{
		{"-setwebproxystate", "Wi-Fi", "off"},
		{"-setsecurewebproxystate", "Wi-Fi", "off"},
		{"-setsocksfirewallproxystate", "Wi-Fi", "off"},
		{"-setautoproxystate", "Wi-Fi", "off"},
		{"-setproxyautodiscovery", "Wi-Fi", "off"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("clear = %v, want %v", got, want)
	}
}

func TestManualProxyMatchesRequiresPACOff(t *testing.T) {
	ok := map[string]string{
		"HTTPEnable": "1", "HTTPProxy": "127.0.0.1", "HTTPPort": "10808",
		"HTTPSEnable": "1", "HTTPSProxy": "127.0.0.1", "HTTPSPort": "10808",
		"SOCKSEnable": "1", "SOCKSProxy": "127.0.0.1", "SOCKSPort": "10808",
		"ProxyAutoConfigEnable": "0",
	}
	if !manualProxyMatches(ok, "127.0.0.1", "10808") {
		t.Fatal("a complete manual proxy should match")
	}
	pacOn := copyProxyValues(ok)
	pacOn["ProxyAutoConfigEnable"] = "1"
	if manualProxyMatches(pacOn, "127.0.0.1", "10808") {
		t.Fatal("PAC still enabled, so the manual proxy is not current")
	}
	httpsOff := copyProxyValues(ok)
	httpsOff["HTTPSEnable"] = "0"
	if manualProxyMatches(httpsOff, "127.0.0.1", "10808") {
		t.Fatal("HTTPS off should not count as the manual proxy")
	}
}

func TestPACProxyMatchesRequiresManualOff(t *testing.T) {
	ok := map[string]string{
		"ProxyAutoConfigEnable":    "1",
		"ProxyAutoConfigURLString": "http://127.0.0.1:10809/pac?t=1",
		"HTTPEnable":               "0",
		"HTTPSEnable":              "0",
		"SOCKSEnable":              "0",
	}
	if !pacProxyMatches(ok, "http://127.0.0.1:10809/pac") {
		t.Fatal("PAC with manual proxies off should match")
	}
	httpOn := copyProxyValues(ok)
	httpOn["HTTPEnable"] = "1"
	if pacProxyMatches(httpOn, "http://127.0.0.1:10809/pac") {
		t.Fatal("leftover HTTP proxy should not count as PAC-only")
	}
}

func TestParseScutilProxyKeepsIPv6Colons(t *testing.T) {
	got := parseScutilProxy("  HTTPEnable : 1\n  HTTPProxy : 2001:db8::1\n  HTTPPort : 10808\n")
	if got["HTTPProxy"] != "2001:db8::1" {
		t.Fatalf("HTTPProxy = %q, want the IPv6 host", got["HTTPProxy"])
	}
	if got["HTTPPort"] != "10808" {
		t.Fatalf("HTTPPort = %q", got["HTTPPort"])
	}
}

func copyProxyValues(in map[string]string) map[string]string {
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}
