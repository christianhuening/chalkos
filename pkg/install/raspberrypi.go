package install

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

type firmwarePin struct {
	name   string
	size   int64
	digest string
}

// Only the files the respective Model B needs to start UEFI. The installer's FAT
// partition is outside the verified store. Never let it choose destination names
// or supply unchecked boot code. Keep config.txt last, after the files it names.
var piFirmwarePins = map[string][]firmwarePin{
	// RPi4_UEFI_Firmware_v1.54-rc.zip
	"raspberry-pi-4": {
		{"RPI_EFI.fd", 3997696, "010f1435124833440c550779ce5bbd39e0bfa709a5bb854c1f416c7c7704e0f5"},
		{"start4.elf", 2303104, "38b179897c4514ad11bc915c3fd2d4b68c51e05df2e42240717655ab92d91aeb"},
		{"fixup4.dat", 5512, "349d772e90351c4012d9b631f64ee9f0bc7587b44c8da97ef0d8994fabd0ea87"},
		{"bcm2711-rpi-4-b.dtb", 54264, "74d0fae95850c9d80cce98f529e724427adccf3b9ae6106940ac66eddc0ad4c5"},
		{"overlays/miniuart-bt.dtbo", 1566, "c38c12945f14ac0c71b609a48c94566b3c323a9cfd39d8cb286799e87e14197e"},
		{"overlays/upstream-pi4.dtbo", 2775, "2a5c9d8c47cb4679fa3aeb8f009ce71411ddd729e653ff6e3202bc0d5f4ebd79"},
		{"config.txt", 243, "2d9ed5d808cb385d8be8d52c80c67af8b8c0a61830da5f09f721f3e251705e17"},
	},
	// RPi5_UEFI_Release_v0.3.zip
	"raspberry-pi-5": {
		{"RPI_EFI.fd", 2031616, "fda5ef5afbfefb519143a06a9f0299517033c8723b75f38c5746bbef2afb6419"},
		{"bcm2712-rpi-5-b.dtb", 76038, "c5432acc8373fa6311e147221b8ba5c8685b957730afac7592c5deac2b27e732"},
		{"config.txt", 331, "cf8f011f2c9796192dee7429a868ace60586dad7b48d1655775396bde2e614f8"},
	},
}

type firmwareFile struct {
	name string
	data []byte
}

// piFirmware checks the installer's pristine copy before any change to the target.
// UEFI can persist settings in the running copy of RPI_EFI.fd at the ESP root.
func (i *Installer) piFirmware(platform string) ([]firmwareFile, error) {
	pins, ok := piFirmwarePins[platform]
	if !ok {
		return nil, nil
	}
	if i.Architecture != "arm64" {
		return nil, errors.New("Raspberry Pi images require arm64")
	}
	if i.BootESP == "" {
		return nil, errors.New("no installer ESP")
	}
	root, err := os.OpenRoot(filepath.Join(i.BootESP, "PIBOOT"))
	if err != nil {
		return nil, err
	}
	defer root.Close()
	return readFirmware(root, pins)
}

func readFirmware(root *os.Root, pins []firmwarePin) ([]firmwareFile, error) {
	files := make([]firmwareFile, 0, len(pins))
	for _, pin := range pins {
		f, err := root.Open(pin.name)
		if err != nil {
			return nil, err
		}
		data, err := io.ReadAll(io.LimitReader(f, pin.size+1))
		f.Close()
		if err != nil {
			return nil, err
		}
		if int64(len(data)) != pin.size || fmt.Sprintf("%x", sha256.Sum256(data)) != pin.digest {
			return nil, fmt.Errorf("%s does not match the pinned firmware, check the board installer", pin.name)
		}
		files = append(files, firmwareFile{pin.name, data})
	}
	return files, nil
}

func (i *Installer) writeFirmware(dir string, files []firmwareFile) error {
	// Reuse a single temporary name even on retry after power loss.
	tmp := filepath.Join(dir, ".pi-firmware.tmp")
	for _, file := range files {
		if err := i.change("write Raspberry Pi firmware " + file.name); err != nil {
			return err
		}
		dst := filepath.Join(dir, file.name)
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		if err := writeSynced(tmp, file.data); err != nil {
			return err
		}
		if err := os.Rename(tmp, dst); err != nil {
			return err
		}
		got, err := os.ReadFile(dst)
		if err != nil {
			return err
		}
		if !bytes.Equal(got, file.data) {
			return fmt.Errorf("firmware verification failed for %s", file.name)
		}
	}
	return nil
}
