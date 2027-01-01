//go:build !nogui && !webui

package main

import (
	"sync"
	"testing"
	"time"

	"github.com/xtls/xray-core/core"
)

func proxyTestApp(apply func(action, addr, pacURL string) error) *app {
	a := &app{cfg: defaultAppConfig(), applyProxy: apply}
	a.cfg.Global.ProxyMode = proxyModeManual
	a.cfg.Global.ListenPort = "10808"
	return a
}

// A stopped core must not let the UI re-apply the configured proxy: doing so
// would point the system at a closed port and make the next start believe the
// proxy was already applied.
func TestSyncSystemProxySkipsStoppedCore(t *testing.T) {
	called := make(chan struct{}, 1)
	a := proxyTestApp(func(action, addr, pacURL string) error {
		called <- struct{}{}
		return nil
	})
	a.lastProxyMode = proxyModeOff

	a.syncSystemProxy(&a.cfg.Global)

	select {
	case <-called:
		t.Fatal("stopped core still applied the system proxy")
	case <-time.After(100 * time.Millisecond):
	}
	if a.lastProxyMode != proxyModeOff {
		t.Fatalf("proxy cache = %q, want it left at %q", a.lastProxyMode, proxyModeOff)
	}
}

// A start must apply the configured mode even when the cache still says it is
// current; the stop that cleared the system proxy may have left it that way.
func TestApplyProxyOnStartReappliesCachedMode(t *testing.T) {
	called := make(chan string, 1)
	a := proxyTestApp(func(action, addr, pacURL string) error {
		called <- action
		return nil
	})
	a.core.instance = &core.Instance{}
	a.lastProxyMode = proxyModeManual
	a.lastProxyAddr = "127.0.0.1:10808"

	a.applyProxyOnStart(&a.cfg.Global)

	select {
	case action := <-called:
		if action != proxyModeManual {
			t.Fatalf("applied action = %q, want %q", action, proxyModeManual)
		}
	case <-time.After(time.Second):
		t.Fatal("start did not apply the configured system proxy")
	}
}

// The clear from a stop and the apply from the next start are both
// asynchronous. They must reach the system in request order, or the clear
// can win the race and leave the freshly started core without a proxy.
func TestSystemProxyRequestsApplyInOrder(t *testing.T) {
	firstStarted := make(chan struct{})
	releaseFirst := make(chan struct{})
	secondDone := make(chan struct{})
	var mu sync.Mutex
	var actions []string

	a := &app{applyProxy: func(action, addr, pacURL string) error {
		mu.Lock()
		actions = append(actions, action)
		n := len(actions)
		mu.Unlock()
		switch n {
		case 1:
			close(firstStarted)
			<-releaseFirst
		case 2:
			close(secondDone)
		}
		return nil
	}}

	a.queueSystemProxy(proxyActionClear, "", "", "", "")
	<-firstStarted
	a.queueSystemProxy(proxyModeManual, "127.0.0.1:10808", "", "", "")
	close(releaseFirst)

	select {
	case <-secondDone:
	case <-time.After(time.Second):
		t.Fatal("the apply queued behind a clear did not run")
	}
	mu.Lock()
	defer mu.Unlock()
	if len(actions) != 2 || actions[0] != proxyActionClear || actions[1] != proxyModeManual {
		t.Fatalf("applied actions = %v, want [%s %s]", actions, proxyActionClear, proxyModeManual)
	}
}

// A failed apply must not leave the cache saying the proxy is current, or
// the next UI event would skip the retry.
func TestFailedProxyApplyClearsCache(t *testing.T) {
	a := proxyTestApp(func(action, addr, pacURL string) error {
		return errString("apply failed")
	})
	a.core.instance = &core.Instance{}

	a.syncSystemProxy(&a.cfg.Global)

	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if a.lastProxyMode == "" && a.lastProxyAddr == "" {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("cache after failed apply = %q %q, want empty", a.lastProxyMode, a.lastProxyAddr)
}

type errString string

func (e errString) Error() string { return string(e) }
