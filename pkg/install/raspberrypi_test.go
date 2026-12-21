package install

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPiFirmwareSelection(t *testing.T) {
	i := &Installer{Architecture: "arm64", BootESP: t.TempDir()}
	write(t, filepath.Join(i.BootESP, "RPI_EFI.fd"), "running firmware")
	if files, err := i.piFirmware("metal"); err != nil || len(files) != 0 {
		t.Fatalf("unexpected firmware on metal: %v, %v", files, err)
	}
	for _, platform := range []string{"raspberry-pi-4", "raspberry-pi-5"} {
		if _, err := i.piFirmware(platform); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("%s without PIBOOT: %v", platform, err)
		}
	}
	write(t, filepath.Join(i.BootESP, "PIBOOT", "RPI_EFI.fd"), "wrong board")
	for _, platform := range []string{"raspberry-pi-4", "raspberry-pi-5"} {
		if _, err := i.piFirmware(platform); err == nil || !strings.Contains(err.Error(), "does not match") {
			t.Fatalf("%s accepted the wrong firmware: %v", platform, err)
		}
	}
}

func TestPiFirmwareRetry(t *testing.T) {
	src, dst := t.TempDir(), t.TempDir()
	root, err := os.OpenRoot(src)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	var pins []firmwarePin
	for _, name := range []string{"RPI_EFI.fd", "overlays/test.dtbo", "config.txt"} {
		write(t, filepath.Join(src, name), name)
		pins = append(pins, firmwarePin{name, int64(len(name)), fmt.Sprintf("%x", sha256.Sum256([]byte(name)))})
	}
	write(t, filepath.Join(src, "EFI/BOOT/BOOTAA64.EFI"), "installer")
	write(t, filepath.Join(dst, "EFI/Linux/chalkos_1.efi"), "node")
	write(t, filepath.Join(src, "config.txt"), "bad config")
	if _, err := readFirmware(root, pins); err == nil || !strings.Contains(err.Error(), "config.txt") {
		t.Fatalf("expected a checksum error for same-size corruption, got %v", err)
	}
	write(t, filepath.Join(src, "config.txt"), "config.txt")
	files, err := readFirmware(root, pins)
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(src, "config.txt"), "changed after preflight")
	stop := errors.New("stop")
	i := &Installer{Change: func(what string) error {
		if strings.Contains(what, "overlays/") {
			return stop
		}
		return nil
	}}
	if err := i.writeFirmware(dst, files); !errors.Is(err, stop) {
		t.Fatalf("interrupted copy: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dst, "config.txt")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("config.txt published early: %v", err)
	}
	write(t, filepath.Join(dst, ".pi-firmware.tmp"), "partial")
	i.Change = nil
	if err := i.writeFirmware(dst, files); err != nil {
		t.Fatal(err)
	}
	for _, pin := range pins {
		if got, err := os.ReadFile(filepath.Join(dst, pin.name)); err != nil || string(got) != pin.name {
			t.Errorf("%s after retry: %q, %v", pin.name, got, err)
		}
	}
	if _, err := os.Stat(filepath.Join(dst, "EFI/BOOT/BOOTAA64.EFI")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("unexpected installer loader: %v", err)
	}
	if got, err := os.ReadFile(filepath.Join(dst, "EFI/Linux/chalkos_1.efi")); err != nil || string(got) != "node" {
		t.Errorf("node UKI: %q, %v", got, err)
	}
}
