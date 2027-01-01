//go:build !windows && !darwin

package main

import (
	"os"
	"os/exec"
	"strings"
)

func applySystemDNSPlatform(servers []string) error {
	iface := linuxDNSInterface()
	if iface == "" {
		return nil
	}
	if len(servers) == 0 {
		runQuiet("resolvectl", "revert", iface)
		return nil
	}
	args := append([]string{"dns", iface}, servers...)
	runQuiet("resolvectl", args...)
	return nil
}

func currentSystemDNSPlatform() ([]string, error) {
	iface := linuxDNSInterface()
	if iface != "" {
		out, err := exec.Command("resolvectl", "dns", iface).Output()
		if err == nil {
			var servers []string
			for _, field := range strings.Fields(string(out)) {
				if strings.Contains(field, ".") || strings.Contains(field, ":") {
					if field != iface && !strings.HasSuffix(field, ":") {
						servers = append(servers, strings.TrimSuffix(field, ":"))
					}
				}
			}
			if len(servers) > 0 {
				return servers, nil
			}
		}
	}
	data, err := os.ReadFile("/etc/resolv.conf")
	if err != nil {
		return nil, err
	}
	var servers []string
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[0] == "nameserver" {
			servers = append(servers, fields[1])
		}
	}
	return servers, nil
}

func linuxDNSInterface() string {
	out, err := exec.Command("sh", "-c", "ip route show default | awk '{print $5; exit}'").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}
