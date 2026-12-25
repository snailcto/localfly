//go:build ignore

// Reject incorrectly labelled release binaries using their executable headers.
package main

import (
	"debug/elf"
	"debug/macho"
	"debug/pe"
	"fmt"
	"os"
	"strings"
)

func verify(path, targetOS, architectures string) error {
	for _, arch := range strings.Split(architectures, ",") {
		if arch != "amd64" && arch != "arm64" {
			return fmt.Errorf("unsupported architecture %q", arch)
		}
		switch targetOS {
		case "windows":
			f, err := pe.Open(path)
			if err != nil {
				return err
			}
			want := uint16(pe.IMAGE_FILE_MACHINE_AMD64)
			if arch == "arm64" {
				want = pe.IMAGE_FILE_MACHINE_ARM64
			}
			got := f.Machine
			f.Close()
			if got != want {
				return fmt.Errorf("PE machine %#x, want %#x", got, want)
			}
		case "linux":
			f, err := elf.Open(path)
			if err != nil {
				return err
			}
			want := elf.EM_X86_64
			if arch == "arm64" {
				want = elf.EM_AARCH64
			}
			got, class := f.Machine, f.Class
			f.Close()
			if got != want || class != elf.ELFCLASS64 {
				return fmt.Errorf("ELF machine %v/%v, want %v/64-bit", got, class, want)
			}
		case "darwin":
			f, err := macho.OpenFat(path)
			want := macho.CpuAmd64
			if arch == "arm64" {
				want = macho.CpuArm64
			}
			found := false
			if err == macho.ErrNotFat {
				thin, openErr := macho.Open(path)
				if openErr != nil {
					return openErr
				}
				found = thin.Cpu == want
				thin.Close()
			} else {
				if err != nil {
					return err
				}
				for _, slice := range f.Arches {
					if slice.Cpu == want {
						found = true
					}
				}
				f.Close()
			}
			if !found {
				return fmt.Errorf("Mach-O is missing %s", arch)
			}
		default:
			return fmt.Errorf("unsupported OS %q", targetOS)
		}
	}
	return nil
}

func main() {
	if len(os.Args) != 4 {
		fmt.Fprintln(os.Stderr, "usage: go run scripts/verify-binary.go FILE OS ARCH[,ARCH]")
		os.Exit(1)
	}
	if err := verify(os.Args[1], os.Args[2], os.Args[3]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Printf("Verified %s: %s/%s\n", os.Args[1], os.Args[2], os.Args[3])
}
