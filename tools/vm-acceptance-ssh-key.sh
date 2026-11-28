# Общая загрузка acceptance_ssh_public_key для Terraform acceptance-vm (ключ в stdout не выводится).
load_acceptance_ssh_public_key_tf_var() {
  if [[ -n "${TF_VAR_acceptance_ssh_public_key:-}" ]]; then
    return 0
  fi
  if [[ -z "${ACCEPTANCE_SSH_PUBLIC_KEY:-}" ]]; then
    local candidate
    for candidate in "${HOME}/.ssh/id_ed25519.pub" "${HOME}/.ssh/id_rsa.pub"; do
      if [[ -f "$candidate" ]]; then
        export TF_VAR_acceptance_ssh_public_key="$(tr -d '\n' <"$candidate")"
        return 0
      fi
    done
  else
    export TF_VAR_acceptance_ssh_public_key="$ACCEPTANCE_SSH_PUBLIC_KEY"
    return 0
  fi
  return 1
}