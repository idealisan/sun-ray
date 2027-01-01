//go:build windows

package main

import (
	"os/exec"
	"strings"
)

func runQuiet(name string, args ...string) {
	_ = exec.Command(name, args...).Run()
}

func applySystemDNSPlatform(servers []string) error {
	ifaces := windowsDNSInterfaces()
	for _, name := range ifaces {
		if len(servers) == 0 {
			runQuiet("netsh", "interface", "ip", "set", "dns", "name="+name, "dhcp")
			continue
		}
		runQuiet("netsh", "interface", "ip", "set", "dns", "name="+name, "static", servers[0])
		for _, extra := range servers[1:] {
			runQuiet("netsh", "interface", "ip", "add", "dns", "name="+name, extra, "index=2")
		}
	}
	return nil
}

func currentSystemDNSPlatform() ([]string, error) {
	ifaces := windowsDNSInterfaces()
	if len(ifaces) == 0 {
		return nil, nil
	}
	out, err := exec.Command("netsh", "interface", "ip", "show", "dns", "name="+ifaces[0]).Output()
	if err != nil {
		return nil, err
	}
	var servers []string
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		cand := fields[len(fields)-1]
		if strings.Count(cand, ".") == 3 || strings.Contains(cand, ":") {
			servers = append(servers, cand)
		}
	}
	return servers, nil
}

func windowsDNSInterfaces() []string {
	out, err := exec.Command("netsh", "interface", "ip", "show", "interfaces").Output()
	if err != nil {
		return nil
	}
	var names []string
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 5 {
			continue
		}
		state := strings.ToLower(fields[3])
		if state != "connected" && fields[3] != "已连接" {
			continue
		}
		names = append(names, strings.Join(fields[4:], " "))
	}
	return names
}
