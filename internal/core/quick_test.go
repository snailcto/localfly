package core

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/png"
	"io"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

func nextReceived(t *testing.T, a *App, id, peer string) {
	t.Helper()
	select {
	case event := <-a.ReceivedEvents():
		if event.MessageID != id || event.PeerID != peer {
			t.Fatalf("wrong received target: %+v", event)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("new incoming message did not generate an auto-open event")
	}
}
func noReceived(t *testing.T, a *App) {
	t.Helper()
	select {
	case event := <-a.ReceivedEvents():
		t.Fatalf("unexpected auto-open: %+v", event)
	default:
	}
}

func TestAutoOpenPreferenceAndReceivedEvents(t *testing.T) {
	a, b := newTestApp(t, "A"), newTestApp(t, "B")
	link(t, a, b)
	if !b.Preferences().AutoOpenReceived || !b.State().Preferences.AutoOpenReceived {
		t.Fatal("auto-open must default to enabled")
	}
	id, err := a.SendText(b.ID, "新收到的文字")
	if err != nil {
		t.Fatal(err)
	}
	m := waitMessage(t, a, id, "sent")
	nextReceived(t, b, id, a.ID)
	noReceived(t, a)
	if err = a.sendText(context.Background(), m); err != nil {
		t.Fatal(err)
	}
	noReceived(t, b)
	if err = b.SetPreferences(Preferences{AutoOpenReceived: false}); err != nil {
		t.Fatal(err)
	}
	id, err = a.SendText(b.ID, "关闭后仍然正常接收")
	if err != nil {
		t.Fatal(err)
	}
	waitMessage(t, a, id, "sent")
	waitMessage(t, b, id, "received")
	noReceived(t, b)
	if err = b.SetPreferences(Preferences{AutoOpenReceived: true}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "完整文件.txt")
	if err = os.WriteFile(path, []byte("文件完整落盘后才打开"), 0600); err != nil {
		t.Fatal(err)
	}
	ids, err := a.SendPaths(b.ID, []string{path})
	if err != nil {
		t.Fatal(err)
	}
	file := waitMessage(t, a, ids[0], "sent")
	received := waitMessage(t, b, ids[0], "received")
	if _, err = os.Stat(received.Path); err != nil {
		t.Fatal(err)
	}
	nextReceived(t, b, file.ID, a.ID)
	if err = a.sendFile(context.Background(), file); err != nil {
		t.Fatal(err)
	}
	noReceived(t, b)
	for i := 0; i < 3; i++ {
		id, err = a.SendText(b.ID, "连续到达")
		if err != nil {
			t.Fatal(err)
		}
		waitMessage(t, a, id, "sent")
	}
	nextReceived(t, b, id, a.ID)
	noReceived(t, b)
	if err = b.SetPreferences(Preferences{AutoOpenReceived: false}); err != nil {
		t.Fatal(err)
	}
	root := b.Root
	b.Close()
	reopened, err := New(Options{Root: root, Listen: "127.0.0.1:0", Logger: log.New(io.Discard, "", 0)})
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	if reopened.Preferences().AutoOpenReceived {
		t.Fatal("auto-open setting did not persist")
	}
	noReceived(t, reopened)
}

func TestQuickConfirmationRetriesWithoutDuplicateDelivery(t *testing.T) {
	a, b := newTestApp(t, "sender"), newTestApp(t, "receiver")
	link(t, a, b)
	input := QuickSendInput{RequestID: randomID(), PeerID: b.ID, Kind: "text", Text: "确认一次，重试仍是同一条消息"}
	const clicks = 6
	results := make(chan []string, clicks)
	failures := make(chan error, clicks)
	var group sync.WaitGroup
	for i := 0; i < clicks; i++ {
		group.Add(1)
		go func() { defer group.Done(); ids, err := a.ConfirmQuick(input); results <- ids; failures <- err }()
	}
	group.Wait()
	close(results)
	close(failures)
	for err := range failures {
		if err != nil {
			t.Fatal(err)
		}
	}
	var ids []string
	for result := range results {
		if ids == nil {
			ids = result
		}
		if !slices.Equal(ids, result) {
			t.Fatal("double confirmation created different resources")
		}
	}
	if err := a.WaitQuick(ids); err != nil {
		t.Fatal(err)
	}
	nextReceived(t, b, ids[0], a.ID)
	if err := a.finish(ids[0], "failed", "模拟成功响应丢失", ""); err != nil {
		t.Fatal(err)
	}
	if err := a.WaitQuick(ids); err == nil || !strings.Contains(err.Error(), "未送达") {
		t.Fatal("failed delivery was reported as sent", err)
	}
	retried, err := a.ConfirmQuick(input)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(retried, ids) {
		t.Fatal("retry changed message identity")
	}
	if err = a.WaitQuick(retried); err != nil {
		t.Fatal(err)
	}
	received, err := b.Messages(a.ID, "")
	if err != nil || len(received) != 1 {
		t.Fatal("retry duplicated delivered content", err)
	}
	noReceived(t, b)
	input.Text = "修改后的内容需要重新确认"
	if _, err = a.ConfirmQuick(input); err == nil {
		t.Fatal("changed confirmation reused the original request")
	}
	if err = a.WaitQuick([]string{randomID()}); err == nil {
		t.Fatal("missing resource reported as delivered")
	}
}

func TestConfirmedQuickSendKeepsExplicitDestination(t *testing.T) {
	a, b, c := newTestApp(t, "sender"), newTestApp(t, "chosen"), newTestApp(t, "other active")
	link(t, a, b)
	link(t, a, c)
	if a.Active() != c.ID {
		t.Fatal("test needs a different active device")
	}
	ids, err := a.SendQuick(QuickSendInput{PeerID: b.ID, Kind: "text", Text: "确认给 B，而不是当前会话 C"})
	if err != nil {
		t.Fatal(err)
	}
	waitMessage(t, a, ids[0], "sent")
	received := waitMessage(t, b, ids[0], "received")
	if received.Text != "确认给 B，而不是当前会话 C" {
		t.Fatal("quick text changed")
	}
	other, _ := c.Messages(a.ID, "")
	if len(other) != 0 {
		t.Fatal("quick send used the changing active device")
	}
	var imageData bytes.Buffer
	if err = png.Encode(&imageData, image.NewNRGBA(image.Rect(0, 0, 3, 2))); err != nil {
		t.Fatal(err)
	}
	ids, err = a.SendQuick(QuickSendInput{PeerID: b.ID, Kind: "image", Image: base64.StdEncoding.EncodeToString(imageData.Bytes())})
	if err != nil {
		t.Fatal(err)
	}
	waitMessage(t, a, ids[0], "sent")
	picture := waitMessage(t, b, ids[0], "received")
	got, err := os.ReadFile(picture.Path)
	if err != nil || !bytes.Equal(got, imageData.Bytes()) {
		t.Fatal("clipboard image did not arrive intact", err)
	}
	path := filepath.Join(t.TempDir(), "预览确认.txt")
	if err = os.WriteFile(path, []byte("confirmed file"), 0600); err != nil {
		t.Fatal(err)
	}
	ids, err = a.SendQuick(QuickSendInput{PeerID: b.ID, Kind: "files", Paths: []string{path}})
	if err != nil {
		t.Fatal(err)
	}
	waitMessage(t, a, ids[0], "sent")
	waitMessage(t, b, ids[0], "received")
	before, _ := a.Messages(b.ID, "")
	for _, input := range []QuickSendInput{
		{PeerID: b.ID, Kind: "text", Text: "  "},
		{PeerID: b.ID, Kind: "image", Image: base64.StdEncoding.EncodeToString([]byte("not an image"))},
		{PeerID: b.ID, Kind: "files", Paths: []string{t.TempDir()}},
		{PeerID: b.ID, Kind: "unsupported"},
		{PeerID: randomID(), Kind: "text", Text: "unpaired"},
	} {
		if _, err = a.SendQuick(input); err == nil {
			t.Fatalf("invalid preview was sent: kind=%s", input.Kind)
		}
	}
	after, _ := a.Messages(b.ID, "")
	if len(after) != len(before) {
		t.Fatal("invalid quick send created history")
	}
}
