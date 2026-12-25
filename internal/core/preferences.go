package core

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"localfly/internal/i18n"
)

type Preferences struct {
	Language          string   `json:"language"`
	ShowAssistant     bool     `json:"showAssistant"`
	AutoOpenReceived  bool     `json:"autoOpenReceived"`
	ClipboardPrompt   bool     `json:"clipboardPrompt"`
	ClipboardShortcut Shortcut `json:"clipboardShortcut"`
}

type Shortcut struct {
	Key       string `json:"key"`
	Modifiers uint32 `json:"modifiers"`
}

func DefaultShortcut() Shortcut { return Shortcut{Key: "V", Modifiers: 7} }
func validateShortcut(s Shortcut) error {
	if len(s.Key) != 1 || !strings.Contains("ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789", s.Key) || s.Modifiers&^uint32(15) != 0 {
		return errors.New("快捷键请使用英文字母或数字，并搭配修饰键")
	}
	primary := s.Modifiers & 7
	if primary == 0 || primary&(primary-1) == 0 {
		return errors.New("请至少搭配 Control、Option、Command 中的两个，避免覆盖常用快捷键")
	}
	if (s.Modifiers == 5 && s.Key == "Q") || (s.Modifiers == 3 && strings.Contains("DHM", s.Key)) {
		return errors.New("此组合用于常见系统操作，请换一个快捷键")
	}
	return nil
}

type PreferencePatch struct {
	Language          *string   `json:"language"`
	ShowAssistant     *bool     `json:"showAssistant"`
	AutoOpenReceived  *bool     `json:"autoOpenReceived"`
	ClipboardPrompt   *bool     `json:"clipboardPrompt"`
	ClipboardShortcut *Shortcut `json:"clipboardShortcut"`
}

func (a *App) UpdatePreferences(patch PreferencePatch) error {
	if patch.Language == nil && patch.ShowAssistant == nil && patch.AutoOpenReceived == nil && patch.ClipboardPrompt == nil && patch.ClipboardShortcut == nil {
		return errors.New("缺少偏好设置")
	}
	a.preferencesMu.Lock()
	defer a.preferencesMu.Unlock()
	p := a.Preferences()
	if patch.Language != nil {
		p.Language = *patch.Language
	}
	if patch.ShowAssistant != nil {
		p.ShowAssistant = *patch.ShowAssistant
	}
	if patch.AutoOpenReceived != nil {
		p.AutoOpenReceived = *patch.AutoOpenReceived
	}
	if patch.ClipboardPrompt != nil {
		p.ClipboardPrompt = *patch.ClipboardPrompt
	}
	if patch.ClipboardShortcut != nil {
		p.ClipboardShortcut = *patch.ClipboardShortcut
	}
	return a.savePreferences(p)
}

type ReceivedEvent struct {
	MessageID string
	PeerID    string
}

func (a *App) Preferences() Preferences {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.preferences
}

func (a *App) SetPreferences(p Preferences) error {
	a.preferencesMu.Lock()
	defer a.preferencesMu.Unlock()
	if p.ClipboardShortcut.Key == "" {
		old := a.Preferences()
		p.ClipboardShortcut = old.ClipboardShortcut
		p.ClipboardPrompt = old.ClipboardPrompt
		p.ShowAssistant = old.ShowAssistant
	}
	if p.Language == "" {
		p.Language = a.Preferences().Language
	}
	return a.savePreferences(p)
}
func (a *App) savePreferences(p Preferences) error {
	if p.Language == "" {
		p.Language = "system"
	}
	if !i18n.Valid(p.Language) {
		return errors.New("不支持的语言")
	}
	if err := validateShortcut(p.ClipboardShortcut); err != nil {
		return err
	}
	shortcut, _ := json.Marshal(p.ClipboardShortcut)
	tx, err := a.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for key, value := range map[string]string{"language": p.Language, "show_assistant": strconv.FormatBool(p.ShowAssistant), "auto_open_received": strconv.FormatBool(p.AutoOpenReceived), "clipboard_prompt": strconv.FormatBool(p.ClipboardPrompt), "clipboard_shortcut": string(shortcut)} {
		if _, err = tx.Exec("INSERT INTO settings(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value", key, value); err != nil {
			return err
		}
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	a.mu.Lock()
	a.preferences = p
	a.revision++
	if !p.AutoOpenReceived {
		select {
		case <-a.receivedEvents:
		default:
		}
	}
	a.mu.Unlock()
	return nil
}

func (a *App) loadPreferences() {
	a.preferences = Preferences{AutoOpenReceived: a.setting("auto_open_received") != "false", ClipboardPrompt: a.setting("clipboard_prompt") != "false", ClipboardShortcut: DefaultShortcut()}
	a.preferences.Language = a.setting("language")
	if !i18n.Valid(a.preferences.Language) {
		a.preferences.Language = "system"
	}
	a.preferences.ShowAssistant = a.setting("show_assistant") != "false"
	if a.setting("show_assistant") == "" {
		var previous struct {
			FloatHidden json.RawMessage `json:"floatHidden"`
		}
		if data, err := os.ReadFile(filepath.Join(a.Root, "ui-state.json")); err == nil && json.Unmarshal(data, &previous) == nil {
			a.preferences.ShowAssistant = string(previous.FloatHidden) != "true" && string(previous.FloatHidden) != "1"
		}
	}
	var shortcut Shortcut
	if json.Unmarshal([]byte(a.setting("clipboard_shortcut")), &shortcut) == nil && validateShortcut(shortcut) == nil {
		a.preferences.ClipboardShortcut = shortcut
	}
}
func (a *App) SetShortcutStatus(detail string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.shortcutError != detail {
		a.shortcutError = detail
		a.revision++
	}
}

// Only newly committed incoming resources generate an event. The one-item
// channel coalesces bursts to the latest conversation without blocking transfer.
func (a *App) notifyReceived(id, peer string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.preferences.AutoOpenReceived {
		return
	}
	event := ReceivedEvent{MessageID: id, PeerID: peer}
	select {
	case a.receivedEvents <- event:
		return
	default:
	}
	select {
	case <-a.receivedEvents:
	default:
	}
	select {
	case a.receivedEvents <- event:
	default:
	}
}

func (a *App) ReceivedEvents() <-chan ReceivedEvent { return a.receivedEvents }
