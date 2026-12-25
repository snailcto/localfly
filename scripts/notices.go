//go:build ignore

// Generates distributable dependency notices without embedding local paths.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func main() {
	if err := generate(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func generate() error {
	if len(os.Args) != 2 {
		return fmt.Errorf("usage: go run scripts/notices.go OUTPUT")
	}
	var output bytes.Buffer
	output.WriteString("LocalFly — Third-party software notices\n\n")
	goroot, err := exec.Command("go", "env", "GOROOT").Output()
	if err != nil {
		return err
	}
	license, err := os.ReadFile(filepath.Join(strings.TrimSpace(string(goroot)), "LICENSE"))
	if err != nil {
		return err
	}
	output.WriteString("Go runtime and standard library\n\n")
	output.Write(license)
	modules, err := exec.Command("go", "list", "-m", "-json", "all").Output()
	if err != nil {
		return err
	}
	decoder := json.NewDecoder(bytes.NewReader(modules))
	for {
		var module struct {
			Path, Version, Dir string
			Main               bool
		}
		if err = decoder.Decode(&module); err == io.EOF {
			break
		} else if err != nil {
			return err
		}
		if module.Main {
			continue
		}
		if module.Dir == "" {
			return fmt.Errorf("dependency missing locally: %s (run go mod download all)", module.Path)
		}
		found := false
		// Some dependencies ship bundled SQLite/libc notices alongside LICENSE.
		entries, err := os.ReadDir(module.Dir)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			name := strings.ToUpper(entry.Name())
			if entry.IsDir() || !(strings.HasPrefix(name, "LICENSE") || strings.HasPrefix(name, "COPYING") || strings.HasPrefix(name, "NOTICE")) {
				continue
			}
			content, err := os.ReadFile(filepath.Join(module.Dir, entry.Name()))
			if err != nil {
				return err
			}
			fmt.Fprintf(&output, "\n\n%s %s — %s\n\n", module.Path, module.Version, entry.Name())
			output.Write(content)
			found = true
		}
		if !found {
			return fmt.Errorf("license missing: %s", module.Path)
		}
	}
	return os.WriteFile(os.Args[1], output.Bytes(), 0644)
}
