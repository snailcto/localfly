package core

import (
	"encoding/json"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

func TestDeviceNameAndDiscoveryAPI(t *testing.T) {
	a := newTestApp(t, "API")
	handler, key := a.LocalHandler(fstest.MapFS{"index.html": {Data: []byte("LocalFly")}})
	server := httptest.NewServer(handler)
	defer server.Close()
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	response, err := client.Get(server.URL + "/?key=" + key)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	post := func(path, body, origin string) int {
		t.Helper()
		req, _ := http.NewRequest(http.MethodPost, server.URL+path, strings.NewReader(body))
		req.Header.Set("Origin", origin)
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		return res.StatusCode
	}
	if post("/api/device", `{"name":"API 新名称"}`, server.URL) != 200 || a.DeviceName() != "API 新名称" {
		t.Fatal("rename API failed")
	}
	if post("/api/device", `{"name":""}`, server.URL) != 400 {
		t.Fatal("empty name accepted")
	}
	if post("/api/device", `{"name":"wrong"}`, "https://outside.invalid") != 403 {
		t.Fatal("foreign origin changed name")
	}
	if post("/api/discover", "{}", server.URL) != 400 {
		t.Fatal("disabled discovery should be explicit")
	}
	a.mu.Lock()
	a.discoveryEnabled = true
	a.discoveryWake = make(chan struct{}, 1)
	a.mu.Unlock()
	if post("/api/discover", "{}", server.URL) != 200 {
		t.Fatal("discovery refresh failed")
	}
	select {
	case <-a.discoveryWake:
	default:
		t.Fatal("refresh not signaled")
	}
	if post("/api/discover", "{}", "https://outside.invalid") != 403 {
		t.Fatal("foreign discovery request accepted")
	}
	a.setDiscoveryError(io.ErrUnexpectedEOF)
	res, err := client.Get(server.URL + "/api/state")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var state State
	if err = json.NewDecoder(res.Body).Decode(&state); err != nil || !state.DiscoveryEnabled || state.DiscoveryError == "" || state.Name != "API 新名称" {
		t.Fatal("discovery/name state missing", err)
	}
}

func restartTestDevice(t *testing.T, previous *App, listen string, discovery bool) *App {
	t.Helper()
	root, id, pin := previous.Root, previous.ID, previous.Fingerprint
	if err := previous.Close(); err != nil {
		t.Fatal(err)
	}
	next, err := New(Options{Root: root, Listen: listen, Discovery: discovery, Logger: log.New(io.Discard, "", 0)})
	if err != nil {
		t.Fatal(err)
	}
	if next.ID != id || next.Fingerprint != pin {
		t.Fatal("restart replaced device credentials")
	}
	return next
}
func peerByID(t *testing.T, a *App, id string) Peer {
	t.Helper()
	for _, p := range a.State().Peers {
		if p.ID == id {
			return p
		}
	}
	t.Fatal("missing peer")
	return Peer{}
}
func TestDiscoveryReconnectAfterBothAddressesChange(t *testing.T) {
	newLAN := func(name string) *App {
		app, err := New(Options{Root: t.TempDir(), Name: name, Listen: ":0", Logger: log.New(io.Discard, "", 0)})
		if err != nil {
			t.Fatal(err)
		}
		return app
	}
	a, b := newLAN("A"), newLAN("B")
	// First use follows the discovered-device path, not a manually entered address.
	if !a.discoverDevice(b.ID, []string{b.Address}) {
		t.Fatal("first discovery failed")
	}
	pair, err := a.RequestPair(b.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err = b.RespondPair(pair.ID, true); err != nil {
		t.Fatal(err)
	}
	firstA, firstB := a.Address, b.Address
	staleB := peerByID(t, a, b.ID)
	sent, err := a.SendText(b.ID, "配对历史")
	if err != nil {
		t.Fatal(err)
	}
	waitMessage(t, a, sent, "sent")
	waitMessage(t, b, sent, "received")
	a = restartTestDevice(t, a, "127.0.0.1:0", false)
	defer a.Close()
	b = restartTestDevice(t, b, "127.0.0.1:0", false)
	defer b.Close()
	if a.Address == firstA || b.Address == firstB {
		t.Fatal("test did not change endpoints")
	}
	oldHostA, _, _ := net.SplitHostPort(firstA)
	newHostA, _, _ := net.SplitHostPort(a.Address)
	if localIP() != "127.0.0.1" && oldHostA == newHostA {
		t.Fatal("test did not change IP")
	}
	if !peerByID(t, a, b.ID).Trusted || !peerByID(t, b, a.ID).Trusted {
		t.Fatal("pair credentials lost")
	}
	// A bad first address must not prevent reaching the second advertised interface.
	if !a.discoverDevice(b.ID, []string{"127.0.0.1:1", b.Address}) || !b.discoverDevice(a.ID, []string{a.Address}) {
		t.Fatal("rediscovery failed")
	}
	if p := peerByID(t, a, b.ID); !p.Trusted || !p.Online || p.Address != b.Address {
		t.Fatal("new address not installed")
	}
	if len(a.State().Pending) != 0 || len(b.State().Pending) != 0 {
		t.Fatal("reconnect asked for pairing")
	}
	if err = a.forgetCurrent(staleB); err != nil {
		t.Fatal(err)
	}
	if !peerByID(t, a, b.ID).Trusted {
		t.Fatal("stale old-address response revoked new connection")
	}
	if _, err = a.Message(sent); err != nil {
		t.Fatal("reconnect lost history")
	}
	for _, direction := range [][2]*App{{a, b}, {b, a}} {
		id, err := direction[0].SendText(direction[1].ID, "换 IP 后无需再次配对")
		if err != nil {
			t.Fatal(err)
		}
		waitMessage(t, direction[0], id, "sent")
		waitMessage(t, direction[1], id, "received")
	}
	var persisted string
	if err = a.db.QueryRow("SELECT address FROM peers WHERE id=?", b.ID).Scan(&persisted); err != nil || persisted != b.Address {
		t.Fatal("new endpoint not persisted", err)
	}
	before := peerByID(t, a, b.ID)
	// An unrelated installed device cannot replace the expected discovered identity.
	stranger := newTestApp(t, "stranger")
	if a.discoverDevice(b.ID, []string{stranger.Address}) {
		t.Fatal("wrong identity accepted")
	}
	if after := peerByID(t, a, b.ID); after.Address != before.Address || after.Fingerprint != before.Fingerprint {
		t.Fatal("unrelated device replaced peer")
	}
	// Same device ID with a new certificate must not inherit prior trust.
	root := stranger.Root
	if err = stranger.Close(); err != nil {
		t.Fatal(err)
	}
	if err = os.Remove(filepath.Join(root, "identity.pem")); err != nil {
		t.Fatal(err)
	}
	if err = os.Remove(filepath.Join(root, "identity-key.pem")); err != nil {
		t.Fatal(err)
	}
	db, err := openStore(root)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec("UPDATE settings SET value=? WHERE key='device_id'", b.ID)
	db.Close()
	if err != nil {
		t.Fatal(err)
	}
	replacement, err := New(Options{Root: root, Listen: "127.0.0.1:0", Logger: log.New(io.Discard, "", 0)})
	if err != nil {
		t.Fatal(err)
	}
	defer replacement.Close()
	if a.discoverDevice(b.ID, []string{replacement.Address}) {
		t.Fatal("replacement credentials inherited trust")
	}
	if after := peerByID(t, a, b.ID); after.Address != before.Address || after.Fingerprint != before.Fingerprint || !after.Trusted {
		t.Fatal("replacement credentials changed saved trust")
	}
}
func TestDeviceNameDefaultRenameAndPersistence(t *testing.T) {
	root := t.TempDir()
	a, err := New(Options{Root: root, Listen: "127.0.0.1:0", Logger: log.New(io.Discard, "", 0)})
	if err != nil {
		t.Fatal(err)
	}
	if a.DeviceName() != defaultDeviceName() {
		t.Fatal("name not initialized from username")
	}
	id, pin := a.ID, a.Fingerprint
	if err = a.Rename("  测试设备 M1  "); err != nil {
		t.Fatal(err)
	}
	if a.DeviceName() != "测试设备 M1" || a.State().Name != "测试设备 M1" {
		t.Fatal("rename missing")
	}
	for _, bad := range []string{" ", "a" + string(rune(10)) + "b", string(make([]byte, 101))} {
		if a.Rename(bad) == nil {
			t.Fatal("invalid name accepted")
		}
	}
	a = restartTestDevice(t, a, "127.0.0.1:0", false)
	defer a.Close()
	if a.DeviceName() != "测试设备 M1" || a.ID != id || a.Fingerprint != pin {
		t.Fatal("rename changed identity or did not persist")
	}
}
func waitDiscovered(t *testing.T, a, b *App, name string) {
	t.Helper()
	deadline := time.Now().Add(35 * time.Second)
	for time.Now().Before(deadline) {
		for _, p := range a.State().Peers {
			if p.ID == b.ID && p.Online && p.Name == name && p.Address == b.Address {
				return
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("multicast discovery did not find device", a.State().DiscoveryError)
}

// Explicit opt-in: uses the host's actual multicast network, no manual Probe calls.
func TestMulticastDiscoveryAndRestart(t *testing.T) {
	if os.Getenv("LOCALFLY_TEST_MDNS") != "1" {
		t.Skip("set LOCALFLY_TEST_MDNS=1 for actual multicast integration")
	}
	a, err := New(Options{Root: t.TempDir(), Listen: ":0", Discovery: true, Logger: log.New(io.Discard, "", 0)})
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	b, err := New(Options{Root: t.TempDir(), Listen: ":0", Discovery: true, Logger: log.New(io.Discard, "", 0)})
	if err != nil {
		t.Fatal(err)
	}
	waitDiscovered(t, a, b, b.DeviceName())
	waitDiscovered(t, b, a, a.DeviceName())
	pair, err := a.RequestPair(b.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err = b.RespondPair(pair.ID, true); err != nil {
		t.Fatal(err)
	}
	if err = b.Rename("M1 自动发现"); err != nil {
		t.Fatal(err)
	}
	waitDiscovered(t, a, b, b.DeviceName())
	b = restartTestDevice(t, b, ":0", true)
	defer b.Close()
	waitDiscovered(t, a, b, b.DeviceName())
	waitDiscovered(t, b, a, a.DeviceName())
	if !peerByID(t, a, b.ID).Trusted || len(a.State().Pending) != 0 {
		t.Fatal("multicast reconnect lost trust")
	}
	id, err := a.SendText(b.ID, "通过自动发现恢复")
	if err != nil {
		t.Fatal(err)
	}
	waitMessage(t, a, id, "sent")
	waitMessage(t, b, id, "received")
}
