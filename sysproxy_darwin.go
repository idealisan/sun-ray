package main

// The macOS implementation drives networksetup, which writes the
// network service preferences. PAC, WPAD, SOCKS and the manual proxies
// are stored separately, and PAC wins while it is enabled, so a mode
// change has to turn the other settings off.

import (
	"fmt"
	"net"
	"os/exec"
	"strings"
)

// applySystemProxyPlatform configures every enabled network service.
func applySystemProxyPlatform(action, addr, pacURL string) error {
	host, port := "", ""
	if action == proxyModeManual {
		var err error
		host, port, err = net.SplitHostPort(addr)
		if err != nil {
			return err
		}
	}
	if action == proxyModePAC && strings.TrimSpace(pacURL) == "" {
		return fmt.Errorf("PAC 地址为空")
	}
	services, err := listDarwinNetworkServices()
	if err != nil {
		return err
	}
	if len(services) == 0 {
		return fmt.Errorf("没有可用的网络服务")
	}
	for _, service := range services {
		for _, cmd := range darwinProxySetup(action, service, host, port, pacURL) {
			if err := runCmd("networksetup", cmd...); err != nil {
				return err
			}
		}
	}
	return nil
}

// darwinProxySetup is the networksetup sequence that puts one service
// into the requested mode and turns the other modes off.
func darwinProxySetup(action, service, host, port, pacURL string) [][]string {
	switch action {
	case proxyModeManual:
		bypass := append([]string{"-setproxybypassdomains", service}, macProxyBypass()...)
		return [][]string{
			{"-setautoproxystate", service, "off"},
			{"-setproxyautodiscovery", service, "off"},
			{"-setwebproxy", service, host, port},
			{"-setsecurewebproxy", service, host, port},
			{"-setsocksfirewallproxy", service, host, port},
			bypass,
		}
	case proxyModePAC:
		return [][]string{
			{"-setwebproxystate", service, "off"},
			{"-setsecurewebproxystate", service, "off"},
			{"-setsocksfirewallproxystate", service, "off"},
			{"-setproxyautodiscovery", service, "off"},
			{"-setautoproxyurl", service, pacURL},
			{"-setautoproxystate", service, "on"},
		}
	}
	return nil
}

// clearSystemProxy turns the proxy off on every network service.
func clearSystemProxy() error {
	services, err := listDarwinNetworkServices()
	if err != nil {
		return err
	}
	if len(services) == 0 {
		return fmt.Errorf("没有可用的网络服务")
	}
	for _, service := range services {
		for _, cmd := range darwinProxyClear(service) {
			if err := runCmd("networksetup", cmd...); err != nil {
				return err
			}
		}
	}
	return nil
}

// darwinProxyClear is the networksetup sequence that removes every mode
// from one service.
func darwinProxyClear(service string) [][]string {
	return [][]string{
		{"-setwebproxystate", service, "off"},
		{"-setsecurewebproxystate", service, "off"},
		{"-setsocksfirewallproxystate", service, "off"},
		{"-setautoproxystate", service, "off"},
		{"-setproxyautodiscovery", service, "off"},
	}
}

// darwinNetworkServices lists the enabled network services.
func darwinNetworkServices() []string {
	services, _ := listDarwinNetworkServices()
	return services
}

func listDarwinNetworkServices() ([]string, error) {
	out, err := exec.Command("networksetup", "-listallnetworkservices").Output()
	if err != nil {
		return nil, err
	}
	var services []string
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "*") || strings.HasPrefix(line, "An asterisk") {
			continue
		}
		services = append(services, line)
	}
	return services, nil
}

// systemProxyIsManual reports whether the system applies the local proxy
// the settings ask for. PAC takes precedence on macOS, so a leftover
// PAC setting means the manual proxy is not what the traffic uses.
func systemProxyIsManual(host, port string) bool {
	return manualProxyMatches(scutilProxy(), host, port)
}

// manualProxyMatches reports whether scutil's proxy dictionary is the
// manual proxy the settings ask for, with PAC turned off.
func manualProxyMatches(values map[string]string, host, port string) bool {
	if values["ProxyAutoConfigEnable"] == "1" || values["ProxyAutoDiscoveryEnable"] == "1" {
		return false
	}
	return values["HTTPEnable"] == "1" && values["HTTPProxy"] == host && values["HTTPPort"] == port &&
		values["HTTPSEnable"] == "1" && values["HTTPSProxy"] == host && values["HTTPSPort"] == port &&
		values["SOCKSEnable"] == "1" && values["SOCKSProxy"] == host && values["SOCKSPort"] == port
}

// systemProxyIsPAC reports whether the system applies the PAC URL the app
// serves.
func systemProxyIsPAC(url string) bool {
	return pacProxyMatches(scutilProxy(), url)
}

// pacProxyMatches reports whether scutil's proxy dictionary is the PAC
// URL the app serves, with the manual proxies turned off.
func pacProxyMatches(values map[string]string, url string) bool {
	if values["ProxyAutoConfigEnable"] != "1" {
		return false
	}
	if values["HTTPEnable"] == "1" || values["HTTPSEnable"] == "1" || values["SOCKSEnable"] == "1" {
		return false
	}
	if values["ProxyAutoDiscoveryEnable"] == "1" {
		return false
	}
	return samePACURL(values["ProxyAutoConfigURLString"], url)
}

// samePACURL compares two PAC URLs without their query, which carries a
// token that changes with every application.
func samePACURL(a, b string) bool {
	if i := strings.IndexByte(a, '?'); i >= 0 {
		a = a[:i]
	}
	if i := strings.IndexByte(b, '?'); i >= 0 {
		b = b[:i]
	}
	return a != "" && a == b
}

// scutilProxy reads the proxy the system applies to the current network.
func scutilProxy() map[string]string {
	out, err := exec.Command("scutil", "--proxy").Output()
	if err != nil {
		return map[string]string{}
	}
	return parseScutilProxy(string(out))
}

// parseScutilProxy splits scutil's dictionary on " : " so an IPv6 host
// keeps its colons. Cutting on the first colon would truncate them.
func parseScutilProxy(out string) map[string]string {
	values := map[string]string{}
	for _, line := range strings.Split(out, "\n") {
		key, value, ok := strings.Cut(line, " : ")
		if !ok {
			continue
		}
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		if key != "" {
			values[key] = value
		}
	}
	return values
}

// runQuiet runs a command and ignores what it says.
func runQuiet(name string, args ...string) {
	_ = exec.Command(name, args...).Run()
}

// runCmd runs a command and returns its error, including the output.
func runCmd(name string, args ...string) error {
	out, err := exec.Command(name, args...).CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			return fmt.Errorf("%s %s: %w", name, strings.Join(args, " "), err)
		}
		return fmt.Errorf("%s %s: %w: %s", name, strings.Join(args, " "), err, msg)
	}
	return nil
}
