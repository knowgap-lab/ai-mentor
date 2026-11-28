# Удаляет только заданные тома acceptance-guest, если их нет в terraform state (облом прошлого apply).
prune_untracked_acceptance_libvirt_volumes() {
  local stack_dir="$1"
  local guest_label="${TF_VAR_guest_label:-ai-mentor-accept-guest}"
  local pool="${TF_VAR_libvirt_pool:-default}"

  if [[ ! "$guest_label" =~ ^ai-mentor-accept-[a-z0-9-]{1,20}$ ]]; then
    echo "vm-hypervisor-libvirt-prune: guest_label invalid" >&2
    return 1
  fi

  local state list_status=0
  state="$(cd "$stack_dir" && terraform state list 2>&1)" || list_status=$?
  if [[ "$list_status" -ne 0 ]]; then
    if [[ "$state" == *"No state file was found"* ]]; then
      state=""
    else
      echo "vm-hypervisor-libvirt-prune: terraform state list failed; not deleting libvirt volumes" >&2
      return 1
    fi
  fi

  local -a pairs=(
    "libvirt_cloudinit_disk.acceptance:${guest_label}-cloudinit.iso"
    "libvirt_volume.acceptance_disk:${guest_label}-disk"
    "libvirt_volume.acceptance_base:${guest_label}-base"
  )

  local entry resource vol_name
  for entry in "${pairs[@]}"; do
    resource="${entry%%:*}"
    vol_name="${entry#*:}"
    if printf '%s\n' "$state" | grep -qxF "$resource"; then
      continue
    fi
    if ! virsh vol-info --pool "$pool" "$vol_name" >/dev/null 2>&1; then
      continue
    fi
    echo "vm-hypervisor-libvirt-prune: deleting untracked volume $vol_name (pool=$pool)"
    if ! virsh vol-delete --pool "$pool" "$vol_name"; then
      echo "vm-hypervisor-libvirt-prune: vol-delete failed for $vol_name" >&2
      return 1
    fi
  done
}