package main

import (
	"bytes"
	"embed"
	"encoding/base64"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
	"time"

	"localfly/internal/core"
	"localfly/internal/desktop"
	"localfly/internal/i18n"
	"localfly/internal/platform"
)

//go:embed web/*
var embedded embed.FS

func main() {
	runtime.LockOSThread()
	home, err := os.UserHomeDir()
	if err != nil {
		log.Fatal(err)
	}
	dataDir := flag.String("data-dir", filepath.Join(home, ".localfly"), "所有本地数据的保存路径")
	name := flag.String("name", "", "设备显示名称（首次默认使用当前用户名）")
	listen := flag.String("listen", "", "局域网监听地址，例如 :53317；默认自动选择并保留端口")
	headless := flag.Bool("headless", false, "仅运行本地网页与传输服务，不创建桌面窗口")
	noDiscovery := flag.Bool("no-discovery", false, "关闭局域网自动发现（仅供开发调试）")
	flag.Parse()
	root, err := filepath.Abs(*dataDir)
	if err != nil {
		log.Fatal(err)
	}
	if err = os.MkdirAll(root, 0700); err != nil {
		log.Fatal(err)
	}
	lock, err := os.OpenFile(filepath.Join(root, ".lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		log.Fatal(err)
	}
	defer lock.Close()
	if err = platform.LockFile(lock); err != nil {
		log.Fatal("此数据目录已有 LocalFly 正在运行，请从菜单栏打开，或使用独立的 --data-dir")
	}
	logfile, err := os.OpenFile(filepath.Join(root, "localfly.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		log.Fatal(err)
	}
	defer logfile.Close()
	logger := log.New(logfile, "", log.LstdFlags)
	app, err := core.New(core.Options{Root: root, Name: *name, Listen: *listen, Discovery: !*noDiscovery, Logger: logger})
	if err != nil {
		log.Fatal(err)
	}
	assets, _ := fs.Sub(embedded, "web")
	handler, key := app.LocalHandler(assets)
	local, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		app.Close()
		log.Fatal(err)
	}
	server := &http.Server{Handler: handler, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 60 * time.Second}
	go func() {
		if e := server.Serve(local); e != nil && e != http.ErrServerClosed {
			logger.Printf("UI server: %v", e)
		}
	}()
	url := "http://" + local.Addr().String() + "/?key=" + key
	fmt.Printf("LocalFly %s\nLAN: %s\nUI: %s\nData: %s\n", app.DeviceName(), app.Address, url, root)
	var once sync.Once
	stopped := make(chan struct{})
	cleanup := func() {
		once.Do(func() {
			close(stopped)
			_ = server.Close()
			_ = app.Close()
			_ = platform.UnlockFile(lock)
		})
	}
	defer cleanup()
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(signals)
	if *headless {
		<-signals
		return
	}
	tr := func(source string) string {
		return i18n.Text(i18n.Resolve(app.Preferences().Language, i18n.SystemLanguage()), source)
	}
	appliedLanguage := ""
	applyLanguage := func() {
		language := i18n.Resolve(app.Preferences().Language, i18n.SystemLanguage())
		if language != appliedLanguage {
			payload, _ := json.Marshal(i18n.Catalog(language))
			desktop.ConfigureLocale(string(payload))
			appliedLanguage = language
		}
	}
	applyLanguage()
	desktop.OnAction = func(action, payload string) {
		peerAtDrop := app.Active()
		go func() {
			var err error
			switch action {
			case "assistantVisible":
				visible := payload == "true"
				err = app.UpdatePreferences(core.PreferencePatch{ShowAssistant: &visible})
			case "nativeReady", "uiLoaded", "uiError":
				logger.Printf("%s: %s", action, payload)
			case "quit":
				cleanup()
				desktop.FinishQuit()
				return
			case "autoOpen":
				value := payload == "true"
				err = app.UpdatePreferences(core.PreferencePatch{AutoOpenReceived: &value})
			case "hotkeyStatus":
				app.SetShortcutStatus(payload)
				if payload == "" {
					logger.Printf("global clipboard shortcut registered")
				} else {
					logger.Printf("global clipboard shortcut: %s", payload)
				}
			case "quickSend":
				var input core.QuickSendInput
				err = json.Unmarshal([]byte(payload), &input)
				if err == nil {
					var ids []string
					ids, err = app.ConfirmQuick(input)
					if len(ids) > 0 {
						_ = app.SetActive(input.PeerID)
					}
					if err == nil {
						desktop.QuickQueued(input.RequestID)
						err = app.WaitQuick(ids)
					}
				}
				detail := ""
				if err != nil {
					detail = err.Error()
				}
				desktop.QuickResult(input.RequestID, detail)
				return
			case "files":
				var paths []string
				if err = json.Unmarshal([]byte(payload), &paths); err == nil {
					_, err = app.SendPaths(peerAtDrop, paths)
				}
			case "image":
				var data []byte
				data, err = base64.StdEncoding.DecodeString(payload)
				if err == nil {
					_, err = app.Upload(peerAtDrop, "拖入图片-"+time.Now().Format("20060102-150405")+".png", int64(len(data)), bytes.NewReader(data))
				}
			case "open", "reveal":
				var path string
				path, err = app.FilePath(payload)
				if err == nil {
					desktop.Open(path, action == "reveal")
				}
			case "save":
				var v struct {
					ID   string `json:"id"`
					Path string `json:"path"`
				}
				if err = json.Unmarshal([]byte(payload), &v); err == nil {
					err = app.SaveFile(v.ID, v.Path)
				}
			case "data":
				desktop.Open(root, false)
			}
			if err != nil {
				desktop.Alert(err.Error())
				return
			}
			if action == "files" || action == "image" {
				desktop.Notice(tr("已加入传送队列"))
			}
			if action == "save" {
				desktop.Notice(tr("文件已保存"))
			}
		}()
	}
	go func() {
		select {
		case <-signals:
			desktop.Quit()
		case <-stopped:
		}
	}()
	go func() {
		for {
			select {
			case <-stopped:
				return
			case event := <-app.ReceivedEvents():
				if app.Preferences().AutoOpenReceived {
					if err := app.SetActive(event.PeerID); err == nil {
						desktop.FocusLatest(event.PeerID)
					} else {
						logger.Printf("open received conversation: %v", err)
					}
				}
			}
		}
	}()
	go func() {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		started := time.Now().UnixMilli()
		lastResult, notice := "", ""
		seenRequests := map[string]bool{}
		var noticeUntil time.Time
		for {
			select {
			case <-stopped:
				return
			case <-ticker.C:
				applyLanguage()
				s := app.State()
				currentRequests := map[string]bool{}
				for _, request := range s.Pending {
					if !request.Incoming {
						continue
					}
					currentRequests[request.ID] = true
					if !seenRequests[request.ID] {
						seenRequests[request.ID] = true
						desktop.Show()
						desktop.Notice(request.Peer.Name + tr(" 请求配对，请核对两端配对码"))
					}
				}
				for id := range seenRequests {
					if !currentRequests[id] {
						delete(seenRequests, id)
					}
				}
				target := tr("尚未连接设备")
				detail := tr("单击预览剪贴板 · 双击会话")
				online := false
				for _, p := range s.Peers {
					if p.ID == s.Active {
						target = p.Name
						online = p.Trusted && p.Online
						if online {
							detail = tr("发送至 ") + p.Name
						} else {
							detail = p.Name + tr(" · 尚未连接")
						}
						break
					}
				}
				var progress float64 = -1
				var total, done int64
				messages, _ := app.Messages(s.Active, "")
				count := 0
				for _, m := range messages {
					if m.Direction == "out" && (m.Status == "queued" || m.Status == "sending") {
						count++
						total += m.Size
						done += s.Transfers[m.ID].Done
					}
				}
				for _, m := range messages {
					if m.Direction != "out" {
						continue
					}
					key := m.ID + ":" + m.Status
					if m.Created >= started && key != lastResult && (m.Status == "sent" || m.Status == "failed" || m.Status == "cancelled") {
						lastResult = key
						noticeUntil = time.Now().Add(7 * time.Second)
						switch m.Status {
						case "sent":
							notice = tr("已发送 · ") + m.Name
							if m.Kind == "text" {
								notice = tr("文字已送达 · ") + target
							}
						case "failed":
							notice = tr("发送失败 · 点击查看并重试")
						case "cancelled":
							notice = tr("已取消传送")
						}
					}
					break
				}
				if count > 0 {
					detail = fmt.Sprintf(tr("正在传送 %d 个资源"), count)
					progress = 0
					if total > 0 {
						progress = float64(done) / float64(total)
					}
				} else if time.Now().Before(noticeUntil) {
					detail = notice
				}
				if len(currentRequests) > 0 {
					detail = tr("收到配对申请 · 点击确认")
				}
				targets := []map[string]string{}
				for _, p := range s.Peers {
					if p.Trusted && p.Online {
						targets = append(targets, map[string]string{"id": p.ID, "name": p.Name})
					}
				}
				b, _ := json.Marshal(map[string]any{"target": target, "peerId": s.Active, "targets": targets, "detail": detail, "online": online, "progress": progress, "autoOpenReceived": s.Preferences.AutoOpenReceived, "showAssistant": s.Preferences.ShowAssistant, "clipboardPrompt": s.Preferences.ClipboardPrompt, "clipboardShortcut": s.Preferences.ClipboardShortcut})
				desktop.Update(string(b))
			}
		}
	}()
	desktop.Run(url, root)
}
