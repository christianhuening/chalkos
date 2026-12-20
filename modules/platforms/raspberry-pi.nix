# UEFI supplies ACPI tables and starts systemd-boot from the USB disk. The installer
# runs on both boards and has no platform identity of its own.
{
  config,
  lib,
  pkgs,
  ...
}:
let
  platform = config.chalkos.platform.name;
  installer = platform == null;
  common = [
    "pcie_brcmstb"
    "xhci_pci"
    "xhci_plat_hcd"
    "uas"
    "usb_storage"
    "sd_mod"
    "mmc_block"
    "sdhci_acpi"
    "sdhci_brcmstb"
    "usbhid"
    "simpledrm"
    # Wired USB adapters, including for Pi 5 where ACPI lacks onboard Ethernet.
    "r8152"
    "ax88179_178a"
    "asix"
    "cdc_ether"
    "cdc_ncm"
    "lan78xx"
  ];
  pi4 = [
    "genet"
    "broadcom"
    "mdio_bcm_unimac"
  ];
  pi5 = [
    "irq_bcm2712_mip"
    "rp1_pci"
    "clk_rp1"
    "pinctrl_rp1"
    "dwc3"
  ];
  drivers =
    common
    ++ lib.optionals (installer || platform == "raspberry-pi-4") pi4
    ++ lib.optionals (installer || platform == "raspberry-pi-5") pi5;
in
{
  assertions = [
    {
      assertion = pkgs.stdenv.hostPlatform.system == "aarch64-linux";
      message = "Raspberry Pi images require system = \"aarch64-linux\"";
    }
  ];
  # Firmware supplies the hardware description. NixOS's dtbs link would keep
  # the full kernel in the system closure in addition to the UKI on the ESP.
  hardware.deviceTree.enable = false;
  chalkos.consoles = lib.mkDefault [
    "ttyAMA0,115200"
    "tty0"
  ];
  # Include the drivers in the filtered module tree before the initrd takes its subset.
  chalkos.kernel.extraModules = drivers;
  boot.initrd.availableKernelModules = drivers;
}
