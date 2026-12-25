package core

import (
	"path/filepath"
	"runtime"
	"testing"
)

func TestStorePathAndPragmas(t *testing.T) {
	name := "用户 data #测试"
	if runtime.GOOS != "windows" {
		name += "?"
	}
	root := filepath.Join(t.TempDir(), name)
	db, err := openStore(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec("INSERT INTO settings(key,value) VALUES('test','保留内容')"); err != nil {
		t.Fatal(err)
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = openStore(root)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var value, mode string
	var foreignKeys, timeout int
	if err = db.QueryRow("SELECT value FROM settings WHERE key='test'").Scan(&value); err != nil || value != "保留内容" {
		t.Fatalf("persistence: %q %v", value, err)
	}
	if err = db.QueryRow("PRAGMA journal_mode").Scan(&mode); err != nil || mode != "wal" {
		t.Fatalf("WAL: %q %v", mode, err)
	}
	if err = db.QueryRow("PRAGMA foreign_keys").Scan(&foreignKeys); err != nil || foreignKeys != 1 {
		t.Fatalf("foreign_keys: %d %v", foreignKeys, err)
	}
	if err = db.QueryRow("PRAGMA busy_timeout").Scan(&timeout); err != nil || timeout != 5000 {
		t.Fatalf("busy_timeout: %d %v", timeout, err)
	}
}
