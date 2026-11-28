#!/usr/bin/env bash
# Создание одноразовой чистой Ubuntu через Terraform libvirt (D321, D340).
set -euo pipefail
ROOT="${ROOT:-$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)}"
VM_STACK="$ROOT/infra/terraform/acceptance-vm"

if [[ -z "${RELEASE_SHA:-}" ]]; then
  RELEASE_SHA="$(git -C "$ROOT" rev-parse HEAD^{commit})"
fi
export RELEASE_SHA

# shellcheck source=/dev/null
source "$ROOT/tools/vm-acceptance-ssh-key.sh"
if ! load_acceptance_ssh_public_key_tf_var; then
  echo "vm-hypervisor-libvirt-apply: задайте TF_VAR_acceptance_ssh_public_key, ACCEPTANCE_SSH_PUBLIC_KEY или ~/.ssh/id_ed25519.pub" >&2
  exit 1
fi

# shellcheck source=/dev/null
source "$ROOT/tools/vm-hypervisor-libvirt-prune.sh"

export LIBVIRT_DEFAULT_URI="${LIBVIRT_DEFAULT_URI:-qemu:///system}"
export TF_VAR_libvirt_uri="$LIBVIRT_DEFAULT_URI"

echo "vm-hypervisor-libvirt-apply: stack=$VM_STACK uri=$LIBVIRT_DEFAULT_URI RELEASE_SHA=$RELEASE_SHA"
(
  cd "$VM_STACK"
  terraform init -input=false
  prune_untracked_acceptance_libvirt_volumes "$VM_STACK"
  prune_untracked_acceptance_libvirt_domain "$VM_STACK"
  terraform apply -auto-approve -input=false
  terraform output -json acceptance_ipv4 2>/dev/null || true
)