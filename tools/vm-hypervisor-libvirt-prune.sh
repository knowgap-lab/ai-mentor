# Состояние Terraform acceptance-vm: пустая строка при отсутствии state-файла; код 1 при прочей ошибке state list.
read_acceptance_terraform_state() {
  local stack_dir="$1"
  local raw list_status=0
  raw="$(cd "$stack_dir" && terraform state list 2>&1)" || list_status=$?
  if [[ "$list_status" -ne 0 ]]; then
    if [[ "$raw" == *"No state file was found"* ]]; then
      printf '%s' ""
      return 0
    fi
    echo "vm-hypervisor-libvirt-prune: terraform state list failed; not changing libvirt" >&2
    return 1
  fi
  printf '%s' "$raw"
  return 0
}

_validate_acceptance_guest_label() {
  local guest_label="$1"
  [[ "$guest_label" =~ ^ai-mentor-accept-[a-z0-9-]{1,20}$ ]]
}

# Удаляет только заданные тома acceptance-guest, если их нет в terraform state (облом прошлого apply).
prune_untracked_acceptance_libvirt_volumes() {
  local stack_dir="$1"
  local guest_label="${TF_VAR_guest_label:-ai-mentor-accept-guest}"
  local pool="${TF_VAR_libvirt_pool:-default}"

  if ! _validate_acceptance_guest_label "$guest_label"; then
    echo "vm-hypervisor-libvirt-prune: guest_label invalid" >&2
    return 1
  fi

  local state
  if ! state="$(read_acceptance_terraform_state "$stack_dir")"; then
    return 1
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

# Снимает домен acceptance-guest с libvirt, если его нет в state (облом прошлого apply).
prune_untracked_acceptance_libvirt_domain() {
  local stack_dir="$1"
  local guest_label="${TF_VAR_guest_label:-ai-mentor-accept-guest}"

  if ! _validate_acceptance_guest_label "$guest_label"; then
    echo "vm-hypervisor-libvirt-prune: guest_label invalid" >&2
    return 1
  fi

  local state
  if ! state="$(read_acceptance_terraform_state "$stack_dir")"; then
    return 1
  fi

  if printf '%s\n' "$state" | grep -qxF "libvirt_domain.acceptance"; then
    return 0
  fi

  local dominfo_out dominfo_status=0
  dominfo_out="$(virsh dominfo "$guest_label" 2>&1)" || dominfo_status=$?
  if [[ "$dominfo_status" -ne 0 ]]; then
    if [[ "$dominfo_out" == *"not found"* ]] || [[ "$dominfo_out" == *"Not Found"* ]]; then
      return 0
    fi
    echo "vm-hypervisor-libvirt-prune: virsh dominfo failed for $guest_label; not changing domains" >&2
    return 1
  fi

  local domstate_out domstate_status=0
  domstate_out="$(virsh domstate "$guest_label" 2>&1)" || domstate_status=$?
  if [[ "$domstate_status" -ne 0 ]]; then
    echo "vm-hypervisor-libvirt-prune: virsh domstate failed for $guest_label; not changing domains" >&2
    return 1
  fi
  case "$domstate_out" in
    "shut off"|shutoff) ;;
    *)
      echo "vm-hypervisor-libvirt-prune: destroying domain $guest_label (state=$domstate_out)"
      if ! virsh destroy "$guest_label"; then
        echo "vm-hypervisor-libvirt-prune: virsh destroy failed for $guest_label" >&2
        return 1
      fi
      ;;
  esac

  echo "vm-hypervisor-libvirt-prune: undefining untracked domain $guest_label"
  if ! virsh undefine "$guest_label"; then
    echo "vm-hypervisor-libvirt-prune: virsh undefine failed for $guest_label" >&2
    return 1
  fi
}