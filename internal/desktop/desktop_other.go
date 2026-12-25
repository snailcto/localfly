//go:build windows || linux || (darwin && !cgo)

package desktop

import (
	"fmt"
	"log"
	"os/exec"
	"runtime"
	"sync"
)

var OnAction func(string, string)

func ConfigureLocale(string) {}

var browserURL string
var browserMu sync.RWMutex
var finished = make(chan struct{})
var finishOnce sync.Once

// The portable host uses the same local-only UI in the default browser. It
// deliberately keeps running after the tab closes, until Ctrl+C / termination.
func Run(url, root string) {
	browserMu.Lock()
	browserURL = url
	browserMu.Unlock()
	fmt.Printf("会话将在默认浏览器打开。关闭标签页后仍继续运行；按 Ctrl+C 退出。\n")
	Show()
	<-finished
}
func Update(string)                 {}
func Alert(message string)          { log.Print(message) }
func Notice(message string)         { log.Print(message) }
func Open(path string, reveal bool) { launch(path) }
func Show() {
	browserMu.RLock()
	url := browserURL
	browserMu.RUnlock()
	if url != "" {
		launch(url)
	}
}
func Quit() {
	if OnAction != nil {
		OnAction("quit", "")
	} else {
		FinishQuit()
	}
}
func FinishQuit()                { finishOnce.Do(func() { close(finished) }) }
func FocusLatest(string)         {} // Browser polling selects the latest active conversation.
func QuickResult(string, string) {}
func QuickQueued(string)         {}

func launch(target string) {
	var command *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		command = exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", target)
	case "darwin":
		command = exec.Command("open", target)
	default:
		command = exec.Command("xdg-open", target)
	}
	if err := command.Start(); err != nil {
		log.Printf("无法打开默认浏览器或文件，请手动打开终端中的 UI 地址：%v", err)
		return
	}
	go func() {
		if err := command.Wait(); err != nil {
			log.Printf("打开浏览器或文件失败：%v", err)
		}
	}()
}
