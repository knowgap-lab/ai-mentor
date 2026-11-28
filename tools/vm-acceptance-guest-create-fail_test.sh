#!/usr/bin/env bash
# create: падение hypervisor не ведёт к SSH wait и second_plan.
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
RELEASE_SHA="$(git -C "$ROOT" rev-parse HEAD^{commit})"
export RELEASE_SHA
export QA_VM_SSH_HOST="ubuntu@acceptance-pending"
export ACCEPTANCE_SSH_PUBLIC_KEY="ssh-ed25519 AAAA create-fail-test"

LOG="$(mktemp)"
trap 'rm -f "$LOG"' EXIT

STUB_DIR="$(mktemp -d)"
trap 'rm -rf "$STUB_DIR" "$LOG"' EXIT

cat >"$STUB_DIR/terraform" <<'STUB'
#!/usr/bin/env bash
sub="${1:-}"
shift || true
case "$sub" in
  init) exit 0 ;;
  apply) exit 0 ;;
  output) echo 'null'; exit 0 ;;
  plan) exit 0 ;;
  *)
    exit 0
    ;;
esac
STUB
chmod +x "$STUB_DIR/terraform"

cat >"$STUB_DIR/ssh" <<'STUB'
#!/usr/bin/env bash
echo "ssh stub must not run" >&2
exit 99
STUB
chmod +x "$STUB_DIR/ssh"

cat >"$STUB_DIR/vm-hypervisor-fail.sh" <<'STUB'
#!/usr/bin/env bash
echo "hypervisor stub fail" >&2
exit 42
STUB
chmod +x "$STUB_DIR/vm-hypervisor-fail.sh"

export PATH="$STUB_DIR:$PATH"
export VM_HYPERVISOR_ACCESS="$STUB_DIR/vm-hypervisor-fail.sh"

# shellcheck source=/dev/null
source "$ROOT/tools/vm-acceptance-guest.sh"

VM_FIELDS_FILE="$(mktemp)"
export VM_FIELDS_FILE
trap 'rm -rf "$STUB_DIR" "$LOG" "$VM_FIELDS_FILE"' EXIT

set +e
guest_step_vm create step_create >"$LOG" 2>&1
create_status=$?
set -e

if [[ "$create_status" -eq 0 ]]; then
  echo "create_fail_test: expected non-zero create, got 0" >&2
  cat "$LOG" >&2
  exit 1
fi
if grep -q 'ssh stub must not run' "$LOG"; then
  echo "create_fail_test: must not invoke ssh after hypervisor failure" >&2
  exit 1
fi
if grep -q 'hostname contains invalid characters' "$LOG"; then
  echo "create_fail_test: must not wait on acceptance-pending" >&2
  exit 1
fi

set +e
guest_step_vm second_plan step_second_plan >>"$LOG" 2>&1
second_plan_ran=$?
set -e

set +e
(
  # shellcheck source=/dev/null
  source "$ROOT/tools/vm-acceptance-guest.sh"
  export RELEASE_SHA QA_VM_SSH_HOST VM_HYPERVISOR_ACCESS ACCEPTANCE_SSH_PUBLIC_KEY
  export VM_FIELDS_FILE
  export PATH
  run_guest_acceptance
) >>"$LOG" 2>&1
overall=$?
set -e

if [[ "$overall" -eq 0 ]]; then
  echo "create_fail_test: run_guest_acceptance must exit non-zero" >&2
  exit 1
fi
if ! grep -q 'skipping guest SSH and post-create steps' "$LOG"; then
  echo "create_fail_test: expected skip message after create fail" >&2
  cat "$LOG" >&2
  exit 1
fi
if ! grep -q 'vm:terraform.second_plan=blocked' "$LOG"; then
  echo "create_fail_test: second_plan must be blocked" >&2
  exit 1
fi

echo "vm-acceptance-guest-create-fail_test: ok"