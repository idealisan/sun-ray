//go:build !windows && !darwin

package main

// The Linux implementation drives gsettings, which covers the GNOME
// desktop. Other desktops are left alone.

import (
	"fmt"
	"net"
	"os/exec"
	"strings"
)

func gnomeIgnoreHosts() string {
	hosts := append([]string{}, localBypassDomains...)
	hosts = append(hosts, localBypassCIDRs...)
	quoted := make([]string, 0, len(hosts))
	for _, host := range hosts {
		quoted = append(quoted, "'"+host+"'")
	}
	return "[" + strings.Join(quoted, ", ") + "]"
}

// applyLinuxProxy sets the GNOME proxy for the current user.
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
	switch action {
	case proxyModeManual:
		if err := runCmd("gsettings", "set", "org.gnome.system.proxy", "mode", "manual"); err != nil {
			return err
		}
		if err := runCmd("gsettings", "set", "org.gnome.system.proxy.http", "host", host); err != nil {
			return err
		}
		if err := runCmd("gsettings", "set", "org.gnome.system.proxy.http", "port", port); err != nil {
			return err
		}
		if err := runCmd("gsettings", "set", "org.gnome.system.proxy.https", "host", host); err != nil {
			return err
		}
		if err := runCmd("gsettings", "set", "org.gnome.system.proxy.https", "port", port); err != nil {
			return err
		}
		if err := runCmd("gsettings", "set", "org.gnome.system.proxy.socks", "host", host); err != nil {
			return err
		}
		if err := runCmd("gsettings", "set", "org.gnome.system.proxy.socks", "port", port); err != nil {
			return err
		}
		return runCmd("gsettings", "set", "org.gnome.system.proxy", "ignore-hosts", gnomeIgnoreHosts())
	case proxyModePAC:
		if err := runCmd("gsettings", "set", "org.gnome.system.proxy", "mode", "auto"); err != nil {
			return err
		}
		return runCmd("gsettings", "set", "org.gnome.system.proxy.autoconfig", "url", pacURL)
	}
	return nil
}

// clearSystemProxy turns the GNOME proxy off.
func clearSystemProxy() error {
	return runCmd("gsettings", "set", "org.gnome.system.proxy", "mode", "none")
}

func gsettingsGet(schema, key string) string {
	out, err := exec.Command("gsettings", "get", schema, key).Output()
	if err != nil {
		return ""
	}
	return strings.Trim(strings.TrimSpace(string(out)), "'")
}

func systemProxyIsManual(host, port string) bool {
	if gsettingsGet("org.gnome.system.proxy", "mode") != "manual" {
		return false
	}
	return gsettingsGet("org.gnome.system.proxy.http", "host") == host &&
		gsettingsGet("org.gnome.system.proxy.http", "port") == port &&
		gsettingsGet("org.gnome.system.proxy.https", "host") == host &&
		gsettingsGet("org.gnome.system.proxy.https", "port") == port
}

func systemProxyIsPAC(url string) bool {
	if gsettingsGet("org.gnome.system.proxy", "mode") != "auto" {
		return false
	}
	got := gsettingsGet("org.gnome.system.proxy.autoconfig", "url")
	if i := strings.IndexByte(got, '?'); i >= 0 {
		got = got[:i]
	}
	if i := strings.IndexByte(url, '?'); i >= 0 {
		url = url[:i]
	}
	return got != "" && got == url
}

// runQuiet runs a command and ignores what it says.
func runQuiet(name string, args ...string) {
	_ = exec.Command(name, args...).Run()
}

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
