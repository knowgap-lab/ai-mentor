#!/usr/bin/env bash
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
# shellcheck source=/dev/null
source "$ROOT/tools/vm-acceptance-ssh-key.sh"

tmpdir="$(mktemp -d)"
trap 'rm -rf "$tmpdir"' EXIT

unset TF_VAR_acceptance_ssh_public_key ACCEPTANCE_SSH_PUBLIC_KEY
export HOME="$tmpdir"
if load_acceptance_ssh_public_key_tf_var; then
  echo "vm-acceptance-ssh-key_test: empty HOME must not load key" >&2
  exit 1
fi

mkdir -p "$HOME/.ssh"
printf '%s\n' 'ssh-ed25519 AAAAfromfile acceptance-file-key' >"$HOME/.ssh/id_ed25519.pub"
unset TF_VAR_acceptance_ssh_public_key ACCEPTANCE_SSH_PUBLIC_KEY
if ! load_acceptance_ssh_public_key_tf_var; then
  echo "vm-acceptance-ssh-key_test: expected key from file" >&2
  exit 1
fi
if [[ "$TF_VAR_acceptance_ssh_public_key" != ssh-ed25519*acceptance-file-key ]]; then
  echo "vm-acceptance-ssh-key_test: wrong key from file" >&2
  exit 1
fi

export ACCEPTANCE_SSH_PUBLIC_KEY="ssh-ed25519 AAAAfromenv acceptance-env-key"
unset TF_VAR_acceptance_ssh_public_key
if ! load_acceptance_ssh_public_key_tf_var; then
  echo "vm-acceptance-ssh-key_test: expected key from env" >&2
  exit 1
fi
if [[ "$TF_VAR_acceptance_ssh_public_key" != "ssh-ed25519 AAAAfromenv acceptance-env-key" ]]; then
  echo "vm-acceptance-ssh-key_test: ACCEPTANCE_SSH_PUBLIC_KEY must win over file" >&2
  exit 1
fi

export TF_VAR_acceptance_ssh_public_key="ssh-ed25519 AAAAalreadyset"
export ACCEPTANCE_SSH_PUBLIC_KEY="ssh-ed25519 AAAAignored"
if ! load_acceptance_ssh_public_key_tf_var; then
  echo "vm-acceptance-ssh-key_test: TF_VAR preset must stay" >&2
  exit 1
fi
if [[ "$TF_VAR_acceptance_ssh_public_key" != "ssh-ed25519 AAAAalreadyset" ]]; then
  echo "vm-acceptance-ssh-key_test: TF_VAR must not be overwritten" >&2
  exit 1
fi

echo "vm-acceptance-ssh-key_test: ok"