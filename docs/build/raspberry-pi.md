---
title: "Boot a Raspberry Pi 4 or 5"
description: "Build experimental arm64 images, prepare local UEFI and USB media and check an install on each board"
---

# Boot a Raspberry Pi 4 or 5

The `raspberry-pi-4` and `raspberry-pi-5` platforms are experimental. A build verifies
the disks without booting a board. Neither board has completed the hardware checks below.
Use a spare machine on an isolated network with a wired connection, DHCP and a display.

Use three separate devices. Leave the microSD card with the board's UEFI firmware in the
Pi. Boot the arm64 installer from a USB stick. Install the node on a USB SSD with at
least 16 GiB. Keep a backup of each device you reuse. Preparing media erases it.

## Build the images

From this checkout, on an arm64 Linux builder with Nix and flakes, run

```sh
nix build --no-link -L .#checks.aarch64-linux.raspberry-pi
nix build -o installer .#packages.aarch64-linux.installer
mkdir -p images
nix build -o images/raspberry-pi-4 .#packages.aarch64-linux.raspberry-pi-4
nix build -o images/raspberry-pi-5 .#packages.aarch64-linux.raspberry-pi-5
```

The check compares each disk's GPT to the partition report, reads the arm64 EFI loader
and UKI and verifies the store against its hash tree. It checks both slot definitions
and the default encryption of STATE on the node images. An x86-64 workstation can use
an arm64 Nix builder. It can also run its own `chalkctl` against the resulting directories.

The GitHub Actions workflow `Raspberry Pi boot media` builds the same targets. Its artifact
holds three archives and `SHA256SUMS`. After downloading and unzipping the artifact for
the commit you trust, check and extract it in an empty working directory with the files.

```sh
sha256sum -c SHA256SUMS
tar --zstd -xf installer.tar.zst
mkdir -p images
tar --zstd -xf raspberry-pi-4.tar.zst -C images
tar --zstd -xf raspberry-pi-5.tar.zst -C images
```

Keep each node's complete directory. The workstation reads the schemas and
`repart.d` beside `chalkos.raw` during installation. The generic builds are unsigned and
accept any client in maintenance mode. The checksum detects damaged downloads.
It does not authenticate the publisher.

For a cluster, pin the checkout that includes these platforms and use the following
arguments in [your own flake](first-image.md). Expose the result as
`packages.aarch64-linux`. Use the cluster's public [Bootstrap CA](../operate/bootstrap-ca.md)
to restrict installation. Keep the private keys off the builder.

```nix
chalkos.lib.mkImages {
  system = "aarch64-linux";
  bootstrapCA = ./bootstrap-ca.pem;
  images = [
    { name = "raspberry-pi-4"; platform = "raspberry-pi-4"; }
    { name = "raspberry-pi-5"; platform = "raspberry-pi-5"; }
  ];
}
```

If the firmware enforces Secure Boot, [sign the installer and node image](sign-images.md)
with a key it trusts. Use the signed copies in all steps below. Without enforcement,
an attacker can replace the UKI and the root hash it supplies to dm-verity.

## Prepare the firmware card

Choose the firmware for the exact board. Record its release and checksum, the board
revision and the EEPROM version. Check the release's instructions before changing
firmware. Use a separate FAT32 microSD card and extract the complete archive to the
root of its first partition. Keep all filenames and directories intact.

| Board | Firmware and settings | Network |
| --- | --- | --- |
| Pi 4B | [PFTF RPi4](https://github.com/pftf/RPi4#installation). Use an MBR card with partition type `0xef`. Start with ACPI and the firmware's default memory limit. | Try the onboard GENET port. Keep a USB adapter available. |
| Pi 5B | [WoR Pi 5 UEFI](https://github.com/worproject/rpi5-uefi). The project is archived. Its authors tested early BCM2712C1 boards and report display problems with newer EEPROMs on D0 boards. Start in ACPI mode. | Use USB Ethernet. The firmware's ACPI support does not cover onboard RP1 Ethernet. |

Use an adapter supported by a driver in the image, for example `r8152` or
`ax88179_178a`. Check the particular adapter's firmware needs. Wi-Fi, netboot,
booting from GPIO peripherals and booting through chalklab are outside this procedure.

Power on with just the firmware card, keyboard and display attached. Enter setup with
Esc and confirm that the UEFI menu appears. If it does not, check the board revision,
card layout, firmware files, power supply and display before trying the USB media.
The firmware card stays separate from the disk that systemd-boot updates.

## Boot the installer

Use `lsblk -o NAME,SIZE,MODEL,SERIAL,MOUNTPOINTS` on the workstation to identify the
installer stick and unmount its partitions. Replace the quoted path below with the
stick's whole-disk path. Check its serial and capacity again before writing.
The command overwrites the selected device.

```sh
stick='/dev/disk/by-id/<installer-stick>'
sudo dd if=installer/chalkos-installer.raw of="$stick" bs=4M conv=fsync status=progress
```

Attach the stick, the target SSD and Ethernet. Cold boot and select the stick's
UEFI entry. The fallback path on its ESP is `EFI/BOOT/BOOTAA64.EFI`. The loader starts
`EFI/Linux/chalkos-installer_1.efi`. The default consoles are `ttyAMA0,115200` and
the screen. Serial routing depends on firmware. The Pi 4 mini UART can need `ttyS0`
instead. Override `chalkos.consoles` in both the installer and node modules if needed.

Read the machine's address and certificate fingerprint from its console. From
[the workstation](../operate/workstation.md), check the maintenance API and identify
the SSD by its serial number.

```sh
chalkctl disks --address=<address> --fingerprint=<fingerprint> --secrets=site.age
```

If the disk list lacks the SSD, check the bridge, power and USB ports. If the
console shows no address, check link and DHCP and try another USB Ethernet adapter.
A reboot into maintenance mode produces a new fingerprint.

## Choose the storage policy and install

Use the [cluster files](../operate/cluster-files.md) for node1. Set the pool's
`imageName` to the board's image and that image's `source.directory` to its build,
for example `images/raspberry-pi-5`. Give the node a stable address, for example
through a DHCP reservation.

The default policy requires TPM 2.0. Keep it when the firmware exposes a usable TPM.
On a board without one, stop unless you accept unencrypted storage. Setting
`spec.encryption.mode` to `none` leaves STATE, including the node's secrets, and VAR
readable from the disk. In that case explicitly choose it at install time and replace
the SSD path below with the one from the disk list.

```yaml title="nodes/node1.yaml"
apiVersion: storage.chalkos.dev/v1alpha1
kind: SystemDisk
metadata: {name: system}
spec:
  disk: {path: /dev/disk/by-id/usb-example-ssd}
  encryption: {mode: none, fallback: none}
```

Use the installer even on a board without a TPM. Writing a node's raw image directly
to the SSD would start first-boot provisioning with the default TPM policy before
the node could receive this document. Never select the firmware card or the disk
marked `boot` as the target.

```sh
chalkctl validate node1
chalkctl install node1 --secrets=site.age --address=<address> --fingerprint=<fingerprint>
```

Once installation finishes, remove the installer stick at reboot. Leave the firmware
card inserted. Select the SSD in UEFI and check that the board boots from it after
a power cycle. See [Install a node](../operate/install.md) for disk refusals.

## Check the board and recover

Record the result of each step separately for Pi 4 and Pi 5. Include the git revision,
UEFI and EEPROM versions, ACPI settings, board revision, USB bridge and Ethernet
adapter, TPM and Secure Boot status and any limitations. Omit secrets and client files.

1. Check cold boot, network, the maintenance API and the target disk as above.
2. Run `chalkctl status node1` and `chalkctl disks node1`. Check the platform, image
   hash, health, VAR and the disk that booted. Run `chalkctl node reboot node1` and check
   that the same node returns with its config and storage.
3. Build another image of the same platform with changed store contents and a new root
   hash. Update the cluster files to use it. Run `chalkctl upgrade node1 --secrets=site.age`
   and check that status shows the new image and its predecessor.
4. Run `chalkctl upgrade node1 --rollback --secrets=site.age`. Confirm that the
   previous hash and config return. [Upgrade nodes](../operate/upgrade.md) describes
   trial boots and failed upgrades.

If the new image cannot boot, select the previous generation in systemd-boot.
If UEFI cannot find the SSD, check the firmware card and try the arm64 fallback
path on the SSD. Boot the installer again to inspect the disks before considering
a reinstall. Keep the existing disk intact while following
[Recover a node](../operate/recover-node.md).
