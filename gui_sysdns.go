//go:build !nogui && !webui

package main

import "strings"

// syncSystemDNS writes the chosen plain DNS servers into the OS when the
// checkbox is on, and puts the previous servers back when it is off.
func (a *app) syncSystemDNS(g *globalConfig) {
	if runningTests() {
		return
	}
	want := g.SystemDNS && systemDNSApplicable(g)
	servers := plainDNSServers(g)
	key := strings.Join(servers, ", ")
	if want == a.systemDNSOn && (!want || key == a.systemDNSKey) {
		return
	}
	if want {
		if !a.systemDNSOn {
			prev, err := currentSystemDNS()
			if err != nil {
				a.addLog("[sun-ray] 读取系统 DNS 失败: " + err.Error())
			} else {
				a.systemDNSPrev = prev
				a.systemDNSHavePrev = true
			}
		}
		if err := applySystemDNS(servers); err != nil {
			a.addLog("[sun-ray] 设置系统 DNS 失败: " + err.Error())
			return
		}
		a.systemDNSOn = true
		a.systemDNSKey = key
		a.addLog("[sun-ray] 已将系统 DNS 设为 " + key)
		return
	}
	a.restoreSystemDNS()
}

// restoreSystemDNS puts back the resolver the app found before it changed
// the system DNS.
func (a *app) restoreSystemDNS() {
	if runningTests() || !a.systemDNSOn {
		return
	}
	prev := a.systemDNSPrev
	if !a.systemDNSHavePrev {
		prev = nil
	}
	if err := applySystemDNS(prev); err != nil {
		a.addLog("[sun-ray] 恢复系统 DNS 失败: " + err.Error())
		return
	}
	a.systemDNSOn = false
	a.systemDNSKey = ""
	a.addLog("[sun-ray] 已恢复系统 DNS")
}
