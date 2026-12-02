#!/bin/bash

set -euo pipefail

source "$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)/base-test.sh"

# Onsen (Hamr#940): omarchy-desktop-env lends a boot-started shell the
# session's variables from the user manager, and refuses when there is no session.
test_tmp=$(mktemp -d)
trap 'rm -rf "$test_tmp"' EXIT
mkdir -p "$test_tmp/bin" "$test_tmp/run"

cat >"$test_tmp/bin/systemctl" <<'STUB'
#!/bin/bash
cat "$SYSTEMCTL_ENV_FILE"
STUB
chmod +x "$test_tmp/bin/systemctl"

run_env() {
  env -u WAYLAND_DISPLAY -u HYPRLAND_INSTANCE_SIGNATURE PATH="$test_tmp/bin:$PATH" \
    XDG_RUNTIME_DIR="$test_tmp/run" SYSTEMCTL_ENV_FILE="$test_tmp/env" \
    "$ROOT/bin/omarchy-desktop-env" "$@"
}

printf 'HOME=/x\nWAYLAND_DISPLAY=wayland-1\nHYPRLAND_INSTANCE_SIGNATURE=abc_123\n' >"$test_tmp/env"
python3 -c 'import socket,sys; socket.socket(socket.AF_UNIX).bind(sys.argv[1])' "$test_tmp/run/wayland-1"

out=$(run_env bash -c 'echo "$WAYLAND_DISPLAY $HYPRLAND_INSTANCE_SIGNATURE"')
[[ $out == "wayland-1 abc_123" ]] || fail "desktop-env runs the command with the session's variables (got: $out)"
pass "desktop-env runs the command with the session's variables"

out=$(run_env)
[[ $out == *"export WAYLAND_DISPLAY=wayland-1"* && $out == *"export HYPRLAND_INSTANCE_SIGNATURE=abc_123"* ]] ||
  fail "desktop-env prints export lines with no command (got: $out)"
pass "desktop-env prints export lines with no command"

rm "$test_tmp/run/wayland-1"
marker="$test_tmp/ran"
if err=$(run_env touch "$marker" 2>&1); then fail "desktop-env exits non-zero when the socket is gone"; fi
[[ ! -e $marker ]] || fail "desktop-env runs nothing without a session"
[[ $err == "no desktop session: nothing to talk to" ]] || fail "desktop-env says why (got: $err)"

printf 'HOME=/x\n' >"$test_tmp/env"
if run_env touch "$marker" 2>/dev/null; then fail "desktop-env exits non-zero with no session variables"; fi
[[ ! -e $marker ]] || fail "desktop-env runs nothing with no session variables"
pass "desktop-env refuses without a desktop session"
