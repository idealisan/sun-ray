package main

// The Windows implementation changes the WinINET settings of the current
// user and tells WinINET about it, so the change takes effect at once.

import (
	"fmt"
	"strings"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const internetSettingsKey = `Software\Microsoft\Windows\CurrentVersion\Internet Settings`

// windowsProxyBypass expands the private ranges into the wildcard patterns
// WinINET understands. Address ranges that do not fall on an octet boundary
// are expanded one second octet at a time.
func windowsProxyBypass() string {
	parts := []string{
		"localhost", "<local>", "*.local", "*.lan", "*.localdomain",
		"*.internal", "*.home.arpa", "*.test", "*.example", "*.invalid",
		"0.*", "10.*", "127.*", "169.254.*",
		"192.0.0.*", "192.0.2.*", "192.168.*",
		"198.18.*", "198.19.*", "198.51.100.*", "203.0.113.*",
	}
	for i := 64; i <= 127; i++ {
		parts = append(parts, fmt.Sprintf("100.%d.*", i))
	}
	for i := 16; i <= 31; i++ {
		parts = append(parts, fmt.Sprintf("172.%d.*", i))
	}
	for i := 224; i <= 255; i++ {
		parts = append(parts, fmt.Sprintf("%d.*", i))
	}
	return strings.Join(parts, ";")
}

// applyWindowsProxy points the system at the local proxy or at the PAC
// file.
func applySystemProxyPlatform(action, addr, pacURL string) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, internetSettingsKey, registry.SET_VALUE|registry.QUERY_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	switch action {
	case proxyModeManual:
		if err := k.SetStringValue("ProxyServer", addr); err != nil {
			return err
		}
		if err := k.SetStringValue("ProxyOverride", windowsProxyBypass()); err != nil {
			return err
		}
		if err := k.SetDWordValue("ProxyEnable", 1); err != nil {
			return err
		}
		// A PAC file or WPAD would win over the manual settings.
		if err := deleteRegValue(k, "AutoConfigURL"); err != nil {
			return err
		}
		if err := k.SetDWordValue("AutoDetect", 0); err != nil {
			return err
		}
	case proxyModePAC:
		if err := k.SetStringValue("AutoConfigURL", pacURL); err != nil {
			return err
		}
		if err := k.SetDWordValue("ProxyEnable", 0); err != nil {
			return err
		}
		if err := k.SetDWordValue("AutoDetect", 0); err != nil {
			return err
		}
	default:
		return nil
	}
	notifyWinINET()
	return nil
}

// clearSystemProxy removes the proxy settings of the current user.
func clearSystemProxy() error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, internetSettingsKey, registry.SET_VALUE|registry.QUERY_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if err := k.SetDWordValue("ProxyEnable", 0); err != nil {
		return err
	}
	if err := deleteRegValue(k, "ProxyServer"); err != nil {
		return err
	}
	if err := deleteRegValue(k, "ProxyOverride"); err != nil {
		return err
	}
	if err := deleteRegValue(k, "AutoConfigURL"); err != nil {
		return err
	}
	if err := deleteRegValue(k, "AutoDetect"); err != nil {
		return err
	}
	notifyWinINET()
	return nil
}

func deleteRegValue(k registry.Key, name string) error {
	err := k.DeleteValue(name)
	if err == registry.ErrNotExist {
		return nil
	}
	return err
}

func systemProxyIsManual(host, port string) bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, internetSettingsKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	enable, _, err := k.GetIntegerValue("ProxyEnable")
	if err != nil || enable == 0 {
		return false
	}
	if detect, _, err := k.GetIntegerValue("AutoDetect"); err == nil && detect != 0 {
		return false
	}
	if pac, _, err := k.GetStringValue("AutoConfigURL"); err == nil && strings.TrimSpace(pac) != "" {
		return false
	}
	server, _, err := k.GetStringValue("ProxyServer")
	if err != nil {
		return false
	}
	want := host + ":" + port
	return server == want || strings.Contains(server, "http="+want) || strings.Contains(server, "https="+want)
}

func systemProxyIsPAC(url string) bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, internetSettingsKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	if enable, _, err := k.GetIntegerValue("ProxyEnable"); err == nil && enable != 0 {
		return false
	}
	pac, _, err := k.GetStringValue("AutoConfigURL")
	if err != nil {
		return false
	}
	return samePACURLWin(pac, url)
}

func samePACURLWin(a, b string) bool {
	if i := strings.IndexByte(a, '?'); i >= 0 {
		a = a[:i]
	}
	if i := strings.IndexByte(b, '?'); i >= 0 {
		b = b[:i]
	}
	return a != "" && a == b
}

// notifyWinINET tells WinINET that the settings changed, so they take
// effect without signing out or restarting the browser.
func notifyWinINET() {
	// wininet.dll exports the wide entry point; looking up the name
	// without the suffix fails, and calling a missing procedure panics.
	proc := windows.NewLazySystemDLL("wininet.dll").NewProc("InternetSetOptionW")
	if err := proc.Find(); err != nil {
		return
	}
	const (
		settingsChanged = 39
		refresh         = 37
	)
	proc.Call(0, settingsChanged, 0, 0)
	proc.Call(0, refresh, 0, 0)
}
