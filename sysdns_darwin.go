//go:build darwin

package main

import (
	"os/exec"
	"strings"
)

func applySystemDNSPlatform(servers []string) error {
	services := darwinNetworkServices()
	if len(services) == 0 {
		return nil
	}
	args := servers
	if len(args) == 0 {
		args = []string{"empty"}
	}
	for _, service := range services {
		cmd := append([]string{"-setdnsservers", service}, args...)
		runQuiet("networksetup", cmd...)
	}
	return nil
}

func currentSystemDNSPlatform() ([]string, error) {
	services := darwinNetworkServices()
	if len(services) == 0 {
		return nil, nil
	}
	out, err := exec.Command("networksetup", "-getdnsservers", services[0]).Output()
	if err != nil {
		return nil, err
	}
	text := strings.TrimSpace(string(out))
	if text == "" || strings.Contains(text, "aren't any") || strings.Contains(text, "There are no") {
		return nil, nil
	}
	var servers []string
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			servers = append(servers, line)
		}
	}
	return servers, nil
}
