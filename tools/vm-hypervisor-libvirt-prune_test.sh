#!/usr/bin/env bash
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
WORKDIR="$(mktemp -d)"
mkdir -p "$WORKDIR/stack"
trap 'rm -rf "$WORKDIR"' EXIT

STUB_BIN="$WORKDIR/bin"
mkdir -p "$STUB_BIN"

STATE_FILE="$WORKDIR/terraform-state.list"
VIRSH_VOLS="$WORKDIR/virsh-vols.txt"
: >"$VIRSH_VOLS"

cat >"$STUB_BIN/terraform" <<STUB
#!/usr/bin/env bash
case "\${1:-}" in
  state)
    if [[ "\${2:-}" == "list" ]]; then
      if [[ "\${TF_STUB_STATE_LIST_FAIL:-}" == 1 ]]; then
        echo "terraform state list stub failure" >&2
        exit 1
      fi
      if [[ "\${TF_STUB_STATE_LIST_NO_STATE:-}" == 1 ]]; then
        echo "No state file was found!" >&2
        exit 1
      fi
      cat "$STATE_FILE"
      exit 0
    fi
    ;;
esac
exit 0
STUB
chmod +x "$STUB_BIN/terraform"

cat >"$STUB_BIN/virsh" <<STUB
#!/usr/bin/env bash
if [[ "\${1:-}" == "vol-info" ]]; then
  pool="\${3:-}"
  name="\${4:-}"
  if grep -qxF "\${pool}:\${name}" "$VIRSH_VOLS"; then
    exit 0
  fi
  exit 1
fi
if [[ "\${1:-}" == "vol-delete" ]]; then
  pool="\${3:-}"
  name="\${4:-}"
  sed -i "\\|^\${pool}:\${name}\$|d" "$VIRSH_VOLS" || true
  echo "deleted \${pool}:\${name}"
  exit 0
fi
exit 1
STUB
chmod +x "$STUB_BIN/virsh"
export VIRSH_VOLS

export PATH="$STUB_BIN:$PATH"
# shellcheck source=/dev/null
source "$ROOT/tools/vm-hypervisor-libvirt-prune.sh"

: >"$STATE_FILE"
unset TF_STUB_STATE_LIST_FAIL TF_STUB_STATE_LIST_NO_STATE
printf '%s\n' 'default:ai-mentor-accept-guest-cloudinit.iso' >>"$VIRSH_VOLS"
printf '%s\n' 'default:ai-mentor-accept-guest-disk' >>"$VIRSH_VOLS"
printf '%s\n' 'default:ai-mentor-accept-guest-base' >>"$VIRSH_VOLS"

prune_untracked_acceptance_libvirt_volumes "$WORKDIR/stack"

for vol in ai-mentor-accept-guest-cloudinit.iso ai-mentor-accept-guest-disk ai-mentor-accept-guest-base; do
  if grep -qxF "default:${vol}" "$VIRSH_VOLS"; then
    echo "prune_test: expected delete of $vol" >&2
    exit 1
  fi
done

printf '%s\n' 'libvirt_volume.acceptance_base' >>"$STATE_FILE"
printf '%s\n' 'default:ai-mentor-accept-guest-base' >>"$VIRSH_VOLS"
printf '%s\n' 'default:ai-mentor-accept-guest-disk' >>"$VIRSH_VOLS"
unset TF_STUB_STATE_LIST_FAIL TF_STUB_STATE_LIST_NO_STATE

prune_untracked_acceptance_libvirt_volumes "$WORKDIR/stack"

if ! grep -qxF 'default:ai-mentor-accept-guest-base' "$VIRSH_VOLS"; then
  echo "prune_test: base in state must not be deleted" >&2
  exit 1
fi
if grep -qxF 'default:ai-mentor-accept-guest-disk' "$VIRSH_VOLS"; then
  echo "prune_test: disk not in state must be deleted" >&2
  exit 1
fi

: >"$STATE_FILE"
: >"$VIRSH_VOLS"
printf '%s\n' 'default:ai-mentor-accept-guest-cloudinit.iso' >>"$VIRSH_VOLS"
printf '%s\n' 'default:ai-mentor-accept-guest-disk' >>"$VIRSH_VOLS"
printf '%s\n' 'default:ai-mentor-accept-guest-base' >>"$VIRSH_VOLS"
unset TF_STUB_STATE_LIST_FAIL
export TF_STUB_STATE_LIST_NO_STATE=1

prune_untracked_acceptance_libvirt_volumes "$WORKDIR/stack"
for vol in ai-mentor-accept-guest-cloudinit.iso ai-mentor-accept-guest-disk ai-mentor-accept-guest-base; do
  if grep -qxF "default:${vol}" "$VIRSH_VOLS"; then
    echo "prune_test: no-state message should allow delete of $vol" >&2
    exit 1
  fi
done

: >"$VIRSH_VOLS"
printf '%s\n' 'default:ai-mentor-accept-guest-cloudinit.iso' >>"$VIRSH_VOLS"
printf '%s\n' 'default:ai-mentor-accept-guest-disk' >>"$VIRSH_VOLS"
printf '%s\n' 'default:ai-mentor-accept-guest-base' >>"$VIRSH_VOLS"
unset TF_STUB_STATE_LIST_NO_STATE
export TF_STUB_STATE_LIST_FAIL=1

set +e
prune_untracked_acceptance_libvirt_volumes "$WORKDIR/stack"
prune_status=$?
set -e
if [[ "$prune_status" -eq 0 ]]; then
  echo "prune_test: expected failure when state list fails" >&2
  exit 1
fi
for vol in ai-mentor-accept-guest-cloudinit.iso ai-mentor-accept-guest-disk ai-mentor-accept-guest-base; do
  if ! grep -qxF "default:${vol}" "$VIRSH_VOLS"; then
    echo "prune_test: volume $vol must remain when state list fails" >&2
    exit 1
  fi
done

echo "vm-hypervisor-libvirt-prune_test: ok"