package main

// System DNS is a GUI runtime action, like the system proxy: the webui
// and the headless build keep the setting but do not change the OS.

// applySystemDNS writes servers to the system resolver. An empty list
// restores DHCP / the automatic setting.
func applySystemDNS(servers []string) error {
	return applySystemDNSPlatform(servers)
}

// currentSystemDNS reads the resolver the system is using now, so it can
// be put back later. An empty list means the system was on automatic DNS.
func currentSystemDNS() ([]string, error) {
	return currentSystemDNSPlatform()
}
