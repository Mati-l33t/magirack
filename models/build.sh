#!/usr/bin/env bash
# Rebuild the 3D parts and their textures. Usage: models/build.sh [part ... | textures]
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
output="$root/web/public/models"
if [[ "${1:-textures}" == textures ]]; then
  blender --background --factory-startup --python-exit-code 1 --python "$root/models/textures.py" \
    -- "$root/web/public/textures" 2>&1 | grep -E "^built|Error"
  [[ $# -eq 0 ]] || exit 0
fi
all=(server nas firewall switch ups drive-small drive-large fan heatsink dimm rack blank console plug power nameplate)
parts=("${@:-${all[@]}}")

mkdir -p "$output"
printf '%s\n' "${parts[@]}" | xargs -P "${JOBS:-3}" -I{} bash -c '
  log=$(blender --background --factory-startup --python-exit-code 1 \
    --python "$1/models/build.py" -- "$2" "$3" 2>&1) || { echo "failed: $2"; echo "$log" | tail -15; exit 1; }
  grep "^built" <<<"$log"
' _ "$root" {} "$output"
