package platform

import (
	"os"
	"path/filepath"
	"testing"
)

func TestExclusiveLockAndRelease(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".lock")
	a, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	b, err := os.OpenFile(path, os.O_RDWR, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	if err = LockFile(a); err != nil {
		t.Fatal(err)
	}
	if err = LockFile(b); err == nil {
		UnlockFile(b)
		t.Fatal("second instance acquired an active lock")
	}
	if err = UnlockFile(a); err != nil {
		t.Fatal(err)
	}
	if err = LockFile(b); err != nil {
		t.Fatal(err)
	}
	if err = UnlockFile(b); err != nil {
		t.Fatal(err)
	}
}

func TestAvailableSpace(t *testing.T) {
	if _, err := AvailableSpace(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if _, err := AvailableSpace(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Fatal("missing directory should fail")
	}
}
