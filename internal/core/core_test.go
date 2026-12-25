package core

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"io/fs"
	"log"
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

func newTestApp(t *testing.T, name string) *App {
	t.Helper()
	a, e := New(Options{Root: t.TempDir(), Name: name, Listen: "127.0.0.1:0", Logger: log.New(io.Discard, "", 0)})
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { a.Close() })
	return a
}
func link(t *testing.T, a, b *App) {
	t.Helper()
	p, e := a.Probe(b.Address)
	if e != nil {
		t.Fatal(e)
	}
	v, e := a.RequestPair(p.ID)
	if e != nil {
		t.Fatal(e)
	}
	s := b.State()
	if len(s.Pending) != 1 || s.Pending[0].Code != v.Code {
		t.Fatal("pairing codes differ")
	}
	if e = b.RespondPair(v.ID, true); e != nil {
		t.Fatal(e)
	}
}
func waitMessage(t *testing.T, a *App, id, status string) Message {
	t.Helper()
	deadline := time.Now().Add(12 * time.Second)
	for time.Now().Before(deadline) {
		m, e := a.Message(id)
		if e == nil && m.Status == status {
			return m
		}
		if e == nil && (m.Status == "failed" || m.Status == "cancelled") && status != "failed" && status != "cancelled" {
			t.Fatalf("unexpected status %s: %s", m.Status, m.Error)
		}
		time.Sleep(10 * time.Millisecond)
	}
	m, e := a.Message(id)
	t.Fatalf("waiting for %s: %+v %v", status, m, e)
	return Message{}
}
func TestPairTransferAndPersistentHistory(t *testing.T) {
	a, b := newTestApp(t, "发送 Mac"), newTestApp(t, "接收 Mac")
	res, e := a.request(context.Background(), Peer{Address: b.Address}, http.MethodPost, "/v1/text", textMeta{randomID(), "未经同意"})
	if e != nil {
		t.Fatal(e)
	}
	if res.StatusCode != 403 {
		t.Fatal("unpaired resource accepted")
	}
	res.Body.Close()
	link(t, a, b)
	id, e := a.SendText(b.ID, "你好，LocalFly 🕊\n<script>只是文字</script>")
	if e != nil {
		t.Fatal(e)
	}
	sent := waitMessage(t, a, id, "sent")
	received := waitMessage(t, b, id, "received")
	if sent.Text != received.Text {
		t.Fatal("text mismatch")
	}
	data := bytes.Repeat([]byte("文件数据-📷-"), 256*1024)
	source := filepath.Join(t.TempDir(), "照片与文稿 🎈.bin")
	if e = os.WriteFile(source, data, 0600); e != nil {
		t.Fatal(e)
	}
	ids, e := a.SendPaths(b.ID, []string{source})
	if e != nil {
		t.Fatal(e)
	}
	out := waitMessage(t, a, ids[0], "sent")
	in := waitMessage(t, b, ids[0], "received")
	got, e := os.ReadFile(in.Path)
	if e != nil || sha256.Sum256(got) != sha256.Sum256(data) {
		t.Fatal("file checksum mismatch", e)
	}
	if out.Path == source {
		t.Fatal("source was not snapshotted")
	}
	empty := filepath.Join(t.TempDir(), "空文件.txt")
	if e = os.WriteFile(empty, nil, 0600); e != nil {
		t.Fatal(e)
	}
	emptyIDs, e := a.SendPaths(b.ID, []string{empty})
	if e != nil {
		t.Fatal(e)
	}
	waitMessage(t, a, emptyIDs[0], "sent")
	emptyIn := waitMessage(t, b, emptyIDs[0], "received")
	emptyInfo, e := os.Stat(emptyIn.Path)
	if e != nil || emptyInfo.Size() != 0 {
		t.Fatal("empty file failed", e)
	}
	os.Remove(source)
	a.finish(out.ID, "failed", "simulate lost acknowledgement", "")
	if e = a.Retry(out.ID); e != nil {
		t.Fatal(e)
	}
	waitMessage(t, a, out.ID, "sent")
	messages, _ := b.Messages(a.ID, "")
	if len(messages) != 3 {
		t.Fatalf("retry created duplicate history: %d", len(messages))
	}
	save := filepath.Join(t.TempDir(), "saved.bin")
	if e = b.SaveFile(in.ID, save); e != nil {
		t.Fatal(e)
	}
	saved, _ := os.ReadFile(save)
	if !bytes.Equal(saved, data) {
		t.Fatal("save mismatch")
	}
	root := b.Root
	identity := b.ID
	pin := b.Fingerprint
	if e = b.Close(); e != nil {
		t.Fatal(e)
	}
	b2, e := New(Options{Root: root, Listen: "127.0.0.1:0", Logger: log.New(io.Discard, "", 0)})
	if e != nil {
		t.Fatal(e)
	}
	defer b2.Close()
	if b2.ID != identity || b2.Fingerprint != pin {
		t.Fatal("identity did not persist")
	}
	messages, e = b2.Messages(a.ID, "")
	if e != nil || len(messages) != 3 {
		t.Fatal("history did not persist", e)
	}
	if len(b2.State().Peers) != 1 || !b2.State().Peers[0].Trusted {
		t.Fatal("trust did not persist")
	}
	if _, e = a.Probe(b2.Address); e != nil {
		t.Fatal(e)
	}
	if e = a.Disconnect(b2.ID); e != nil {
		t.Fatal(e)
	}
	if b2.State().Peers[0].Trusted {
		t.Fatal("disconnect did not revoke peer")
	}
	if _, e = a.SendText(b2.ID, "blocked"); e == nil {
		t.Fatal("send after disconnect allowed")
	}
	if len(b2.State().Peers) != 1 || !b2.State().Peers[0].Known {
		t.Fatal("disconnect hid history")
	}
}
func TestApprovalExpiryAndPinnedIdentity(t *testing.T) {
	a, b, c := newTestApp(t, "A"), newTestApp(t, "B"), newTestApp(t, "C")
	p, e := a.Probe(b.Address)
	if e != nil {
		t.Fatal(e)
	}
	v, e := a.RequestPair(p.ID)
	if e != nil {
		t.Fatal(e)
	}
	res, e := c.request(context.Background(), Peer{ID: a.ID, Address: a.Address, Fingerprint: a.Fingerprint}, http.MethodPost, "/v1/pair-result", pairResult{v.ID, true})
	if e != nil {
		t.Fatal(e)
	}
	if res.StatusCode != 403 {
		t.Fatal("unrelated peer approved request")
	}
	res.Body.Close()
	if e = b.RespondPair(v.ID, false); e != nil {
		t.Fatal(e)
	}
	if len(a.State().Pending) != 0 {
		t.Fatal("rejected request persisted")
	}
	if _, e = a.SendText(b.ID, "not yet"); e == nil {
		t.Fatal("rejected peer could send")
	}
	v, e = a.RequestPair(p.ID)
	if e != nil {
		t.Fatal(e)
	}
	b.mu.Lock()
	expired := b.pending[v.ID]
	expired.Expires = time.Now().Add(-time.Second).UnixMilli()
	b.pending[v.ID] = expired
	b.mu.Unlock()
	if e = b.RespondPair(v.ID, true); e == nil {
		t.Fatal("expired request accepted")
	}
	bad := p
	bad.Fingerprint = strings.Repeat("0", 64)
	if res, e = a.request(context.Background(), bad, http.MethodGet, "/v1/info", nil); e == nil {
		res.Body.Close()
		t.Fatal("changed certificate accepted")
	}
}

func TestAutomaticReconnect(t *testing.T) {
	a, b := newTestApp(t, "A"), newTestApp(t, "B")
	link(t, a, b)
	root, address := b.Root, b.Address
	if e := b.Close(); e != nil {
		t.Fatal(e)
	}
	waitOnline := func(app *App, id string, online bool) {
		t.Helper()
		deadline := time.Now().Add(9 * time.Second)
		for time.Now().Before(deadline) {
			for _, p := range app.State().Peers {
				if p.ID == id && p.Trusted && p.Online == online {
					return
				}
			}
			time.Sleep(25 * time.Millisecond)
		}
		t.Fatalf("automatic connection did not reach online=%v", online)
	}
	waitOnline(a, b.ID, false)
	b2, e := New(Options{Root: root, Listen: address, Logger: log.New(io.Discard, "", 0)})
	if e != nil {
		t.Fatal(e)
	}
	defer b2.Close()
	waitOnline(a, b2.ID, true)
	waitOnline(b2, a.ID, true)
	id, e := a.SendText(b2.ID, "网络恢复后直接发送，无需再次配对")
	if e != nil {
		t.Fatal(e)
	}
	waitMessage(t, a, id, "sent")
	waitMessage(t, b2, id, "received")
}
func TestFileValidationAndCancellation(t *testing.T) {
	a, b := newTestApp(t, "A"), newTestApp(t, "B")
	link(t, a, b)
	for _, name := range []string{"../secret", "..", "a/b", "a\\b", "bad\x00name"} {
		if validName(name) {
			t.Fatalf("unsafe filename accepted %q", name)
		}
	}
	if _, e := a.SendPaths(b.ID, []string{t.TempDir()}); e == nil {
		t.Fatal("folder accepted")
	}
	for _, tc := range []fileMeta{{randomID(), "../escape", 3, ""}, {randomID(), "safe.bin", 10, ""}} {
		meta, _ := json.Marshal(tc)
		req, _ := http.NewRequest(http.MethodPost, "https://"+b.Address+"/v1/file", strings.NewReader("abc"))
		req.Header.Set("X-LocalFly-Resource", base64.RawURLEncoding.EncodeToString(meta))
		res, e := a.client(Peer{ID: b.ID, Fingerprint: b.Fingerprint}, nil).Do(req)
		if e != nil {
			t.Fatal(e)
		}
		if res.StatusCode != 400 {
			t.Fatal("invalid file metadata accepted")
		}
		res.Body.Close()
	}
	// Hold an incoming stream open, then cancel from the receiving application.
	id := randomID()
	reader, writer := io.Pipe()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	defer writer.Close()
	meta, _ := json.Marshal(fileMeta{id, "partial.bin", 1 << 20, "application/octet-stream"})
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://"+b.Address+"/v1/file", reader)
	req.ContentLength = 1 << 20
	req.Header.Set("X-LocalFly-Resource", base64.RawURLEncoding.EncodeToString(meta))
	result := make(chan error, 1)
	go func() {
		res, e := a.client(Peer{ID: b.ID, Fingerprint: b.Fingerprint}, nil).Do(req)
		if res != nil {
			res.Body.Close()
		}
		result <- e
	}()
	go func() { _, _ = writer.Write(make([]byte, 1024)) }()
	waitMessage(t, b, id, "receiving")
	if e := b.Cancel(id); e != nil {
		t.Fatal(e)
	}
	waitMessage(t, b, id, "cancelled")
	cancel()
	writer.Close()
	select {
	case <-result:
	case <-time.After(5 * time.Second):
		t.Fatal("cancelled request did not stop")
	}
	if _, e := b.FilePath(id); e == nil {
		t.Fatal("incomplete file was exposed")
	}
	noReceived(t, b)
	files, _ := os.ReadDir(filepath.Join(b.Root, "tmp"))
	if len(files) != 0 {
		t.Fatal("temporary files not cleaned")
	}
}
func TestHistoryPaginationAndRecovery(t *testing.T) {
	a := newTestApp(t, "history")
	peer := randomID()
	now := time.Now().UnixMilli()
	for i := 0; i < 165; i++ {
		if e := a.insertMessage(Message{ID: randomID(), PeerID: peer, Direction: "in", Kind: "text", Text: "row", Status: "received", Created: now}); e != nil {
			t.Fatal(e)
		}
	}
	seen := map[string]bool{}
	before := ""
	for {
		rows, e := a.Messages(peer, before)
		if e != nil {
			t.Fatal(e)
		}
		if len(rows) == 0 {
			break
		}
		for _, m := range rows {
			if seen[m.ID] {
				t.Fatal("pagination duplicated row")
			}
			seen[m.ID] = true
		}
		before = rows[len(rows)-1].ID
	}
	if len(seen) != 165 {
		t.Fatal("pagination lost history", len(seen))
	}
	if _, e := a.Messages(randomID(), before); e == nil {
		t.Fatal("cross-conversation cursor accepted")
	}
	id := randomID()
	if e := a.insertMessage(Message{ID: id, PeerID: peer, Direction: "out", Kind: "file", Name: "unfinished", Status: "sending", Created: now}); e != nil {
		t.Fatal(e)
	}
	a.Close()
	b, e := New(Options{Root: a.Root, Listen: "127.0.0.1:0", Logger: log.New(io.Discard, "", 0)})
	if e != nil {
		t.Fatal(e)
	}
	defer b.Close()
	m, e := b.Message(id)
	if e != nil || m.Status != "failed" {
		t.Fatal("startup did not recover interrupted transfer")
	}
}
func TestLocalSessionAndOrigin(t *testing.T) {
	a := newTestApp(t, "local")
	assets := fstest.MapFS{"index.html": &fstest.MapFile{Data: []byte("LocalFly")}}
	var assetFS fs.FS = assets
	handler, key := a.LocalHandler(assetFS)
	srv := httptest.NewServer(handler)
	defer srv.Close()
	res, e := http.Get(srv.URL + "/api/state")
	if e != nil {
		t.Fatal(e)
	}
	if res.StatusCode != 401 {
		t.Fatal("unauthenticated UI exposed")
	}
	res.Body.Close()
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	res, e = client.Get(srv.URL + "/?key=" + key)
	if e != nil {
		t.Fatal(e)
	}
	res.Body.Close()
	res, e = client.Get(srv.URL + "/api/state")
	if e != nil || res.StatusCode != 200 {
		t.Fatal("session bootstrap failed", e)
	}
	res.Body.Close()
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/probe", strings.NewReader(`{"address":"8.8.8.8:443"}`))
	req.Header.Set("Origin", "https://untrusted.example")
	res, e = client.Do(req)
	if e != nil {
		t.Fatal(e)
	}
	if res.StatusCode != 403 {
		t.Fatal("cross-origin mutation accepted")
	}
	res.Body.Close()
	req, _ = http.NewRequest(http.MethodPost, srv.URL+"/api/probe", strings.NewReader(`{"address":"8.8.8.8:443"}`))
	req.Header.Set("Origin", srv.URL)
	res, e = client.Do(req)
	if e != nil {
		t.Fatal(e)
	}
	if res.StatusCode != 400 {
		t.Fatal("public network address accepted")
	}
	res.Body.Close()
	postPreference := func(body any, origin string) int {
		t.Helper()
		data, e := json.Marshal(body)
		if e != nil {
			t.Fatal(e)
		}
		req, e := http.NewRequest(http.MethodPost, srv.URL+"/api/preferences", bytes.NewReader(data))
		if e != nil {
			t.Fatal(e)
		}
		req.Header.Set("Origin", origin)
		response, e := client.Do(req)
		if e != nil {
			t.Fatal(e)
		}
		defer response.Body.Close()
		return response.StatusCode
	}
	if status := postPreference(map[string]bool{}, srv.URL); status != 400 {
		t.Fatal("missing preference silently changed settings", status)
	}
	if status := postPreference(map[string]bool{"autoOpenReceived": false}, srv.URL); status != 200 {
		t.Fatal("could not save preference", status)
	}
	if a.State().Preferences.AutoOpenReceived {
		t.Fatal("saved preference not exposed in state")
	}
	if status := postPreference(map[string]bool{"autoOpenReceived": true}, "https://untrusted.example"); status != 403 {
		t.Fatal("cross-origin preference update allowed", status)
	}
	if a.Preferences().AutoOpenReceived {
		t.Fatal("rejected request modified preference")
	}
	// Localhost cookies are not scoped by port. Independent instances must not
	// overwrite each other's session in a shared browser profile.
	b := newTestApp(t, "second")
	other, otherKey := b.LocalHandler(assetFS)
	otherServer := httptest.NewServer(other)
	defer otherServer.Close()
	res, e = client.Get(otherServer.URL + "/?key=" + otherKey)
	if e != nil {
		t.Fatal(e)
	}
	res.Body.Close()
	res, e = client.Get(srv.URL + "/api/state")
	if e != nil || res.StatusCode != 200 {
		t.Fatal("second instance overwrote the first session", e)
	}
	res.Body.Close()
}
