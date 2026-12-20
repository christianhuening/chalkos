# Check both the partition table the firmware sees and the image chalkctl installs.
{ pkgs, images }:
let
  types = pkgs.lib.importJSON ../../pkg/arch/gpt-types.json;
  bootmedia = pkgs.chalkos.buildGoProgram {
    pname = "bootmedia";
    paths = pkgs.chalkos.treeGoPaths;
    subPackages = [ "test/bootmedia" ];
  };
in
pkgs.runCommand "chalkos-raspberry-pi"
  {
    nativeBuildInputs = [
      bootmedia
      pkgs.jq
      pkgs.util-linux
    ];
  }
  ''
    check() {
      local dir=$1 platform=$2
      sfdisk --json "$dir"/*.raw | jq -e --argjson types '${builtins.toJSON types}' \
        --slurpfile report "$dir/repart-output.json" '
        .partitiontable as $gpt | $report[0] as $parts |
        $gpt.label == "gpt" and ($gpt.partitions | length) == 3 and
        [$parts[].type] == ["esp", "usr-arm64-verity", "usr-arm64"] and
        all(range(3); . as $i | $gpt.partitions[$i] as $p | $parts[$i] as $r |
            $p.type == $types[$r.type] and ($p.uuid | ascii_downcase) == ($r.uuid | ascii_downcase) and
            $p.start * $gpt.sectorsize == $r.offset and $p.size * $gpt.sectorsize == $r.raw_size)
      ' >/dev/null
      bootmedia "$dir" arm64 "$platform"
      if [[ -n "$platform" ]]; then
        for slot in a b; do
          grep -qx 'Type=usr-arm64' "$dir"/repart.d/*-store-"$slot".conf
          grep -qx 'Type=usr-arm64-verity' "$dir"/repart.d/*-store-verity-"$slot".conf
        done
        grep -qx 'Encrypt=tpm2' "$dir"/repart.d/50-state.conf
      fi
    }
    check ${images.installer} ""
    check ${images.raspberry-pi-4} raspberry-pi-4
    check ${images.raspberry-pi-5} raspberry-pi-5
    touch $out
  ''
