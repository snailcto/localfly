package core

import (
	"io"
	"log"
	"os"
	"path/filepath"
	"testing"
)

func TestClipboardPreferencesMergeAndPersist(t *testing.T) {
	a := newTestApp(t, "preferences")
	original := a.Preferences()
	if !original.AutoOpenReceived || !original.ClipboardPrompt || original.ClipboardShortcut != DefaultShortcut() {
		t.Fatal("unexpected clipboard defaults", original)
	}
	disabled := false
	if err := a.UpdatePreferences(PreferencePatch{ClipboardPrompt: &disabled}); err != nil {
		t.Fatal(err)
	}
	if !a.Preferences().AutoOpenReceived || a.Preferences().ClipboardPrompt {
		t.Fatal("partial change reset another preference")
	}
	custom := Shortcut{Key: "F", Modifiers: 6}
	if err := a.UpdatePreferences(PreferencePatch{ClipboardShortcut: &custom}); err != nil {
		t.Fatal(err)
	}
	if a.Preferences().ClipboardPrompt || !a.Preferences().AutoOpenReceived {
		t.Fatal("shortcut update reset switches")
	}
	root := a.Root
	a.Close()
	reopened, err := New(Options{Root: root, Listen: "127.0.0.1:0", Logger: log.New(io.Discard, "", 0)})
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	p := reopened.Preferences()
	if p.ClipboardShortcut != custom || p.ClipboardPrompt || !p.AutoOpenReceived {
		t.Fatal("clipboard preferences did not persist", p)
	}
	before := p
	for _, bad := range []Shortcut{{Key: "V", Modifiers: 1}, {Key: "Space", Modifiers: 7}, {Key: "Q", Modifiers: 5}, {Key: "D", Modifiers: 3}, {Key: "V", Modifiers: 32}} {
		if err = reopened.UpdatePreferences(PreferencePatch{ClipboardShortcut: &bad, AutoOpenReceived: &disabled}); err == nil {
			t.Fatal("invalid system shortcut accepted", bad)
		}
		if reopened.Preferences() != before {
			t.Fatal("rejected shortcut modified settings")
		}
	}
	reopened.SetShortcutStatus("组合被占用")
	if reopened.State().ShortcutError != "组合被占用" {
		t.Fatal("registration failure not exposed")
	}
	reopened.SetShortcutStatus("")
	if reopened.State().ShortcutError != "" {
		t.Fatal("registration status did not recover")
	}
}

func TestLanguageAndAssistantPreferences(t *testing.T) {
	a := newTestApp(t, "locale")
	if p := a.Preferences(); p.Language != "system" || !p.ShowAssistant {
		t.Fatal("unexpected defaults", p)
	}
	language, visible := "en", false
	if err := a.UpdatePreferences(PreferencePatch{Language: &language, ShowAssistant: &visible}); err != nil {
		t.Fatal(err)
	}
	before := a.Preferences()
	invalid := "../../invalid"
	visible = true
	if err := a.UpdatePreferences(PreferencePatch{Language: &invalid, ShowAssistant: &visible}); err == nil {
		t.Fatal("invalid language accepted")
	}
	if a.Preferences() != before {
		t.Fatal("invalid patch changed settings")
	}
	root := a.Root
	a.Close()
	reopened, err := New(Options{Root: root, Listen: "127.0.0.1:0", Logger: log.New(io.Discard, "", 0)})
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	if reopened.Preferences() != before {
		t.Fatal("language or assistant visibility did not persist")
	}
}

func TestAssistantLegacyVisibility(t *testing.T) {
	for _, literal := range []string{"true", "1"} {
		root := t.TempDir()
		if err := os.WriteFile(filepath.Join(root, "ui-state.json"), []byte(`{"floatHidden":`+literal+`}`), 0600); err != nil {
			t.Fatal(err)
		}
		a, err := New(Options{Root: root, Listen: "127.0.0.1:0", Logger: log.New(io.Discard, "", 0)})
		if err != nil {
			t.Fatal(err)
		}
		if a.Preferences().ShowAssistant {
			t.Fatal("legacy hidden preference lost")
		}
		a.Close()
	}
}
