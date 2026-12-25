#!/bin/bash

# Bring a fresh install of Omarchy onto the Onsen edition, up to its first
# onsen update. With the YubiKey inserted, as yourself, not root:
#
#   curl -fsSLO https://raw.githubusercontent.com/lkingland/onsen/master/bootstrap.sh
#   bash bootstrap.sh [--no-update]
#
# Each step is skipped when it is already done, so it can be run again. It
# writes in your home directory only, except through pacman and systemctl,
# and shows each of those commands before running it.
#
# --no-update stops before the first onsen update.

set -euo pipefail

# The edition's signing key. What is built here must be signed by it.
KEY=636BA636F68745C4BAAEC94BBD4AFF90A059D17A
KEY_URL=https://github.com/lkingland.gpg

SMARTSOCKET=$HOME/src/github.com/lkingland/smartsocket
ONSEN=$HOME/src/kingland.io/onsen
PKGBUILDS=$HOME/src/kingland.io/omarchy-pkgs

say() {
  echo "==> $*"
}

die() {
  echo "==> $*" >&2
  exit 1
}

# show_run prints a command, then runs it.
show_run() {
  echo "    $*"
  "$@"
}

check_machine() {
  if (( $(id -u) == 0 )); then
    die "Run this as yourself, not as root. It asks for sudo where it needs it."
  fi

  local cmd
  for cmd in curl git gpg make; do
    command -v "$cmd" >/dev/null || die "$cmd is not installed. Is this an Omarchy install?"
  done

  if ! gpg --card-status >/dev/null 2>&1; then
    die "No YubiKey answers (gpg --card-status). Insert it and run this again. If it is inserted and ~/.gnupg came from a backup, its scdaemon.conf reads the card through pcscd: sudo pacman -S pcsclite ccid, then sudo systemctl enable --now pcscd.socket."
  fi
}

install_packages() {
  local pkg missing=()
  for pkg in pcsclite ccid jujutsu go; do
    pacman -Qq "$pkg" >/dev/null 2>&1 || missing+=("$pkg")
  done

  if (( ${#missing[@]} > 0 )); then
    say "Installing ${missing[*]}."
    show_run sudo pacman -S --needed --noconfirm "${missing[@]}"
  fi

  if ! systemctl is-enabled --quiet pcscd.socket || ! systemctl is-active --quiet pcscd.socket; then
    say "Enabling pcscd.socket, which the card is read through."
    show_run sudo systemctl enable --now pcscd.socket
  fi
}

import_key() {
  if ! gpg --batch --list-keys "$KEY" >/dev/null 2>&1; then
    say "Importing the edition's signing key."
    curl -fsSL "$KEY_URL" | gpg --batch --import
    gpg --batch --list-keys "$KEY" >/dev/null 2>&1 || die "$KEY_URL does not hold the edition's key, $KEY."
  fi
}

# check_commit stops unless a revision is signed by the edition's key. A good
# signature by any other key in the keyring is not enough.
check_commit() {
  local dir=$1 rev=$2 commit status
  commit=$(git -C "$dir" rev-parse --verify --quiet "$rev^{commit}") ||
    die "$dir has no commit at $rev. If a clone was cut short, remove the directory and run this again."

  if ! status=$(git -C "$dir" verify-commit --raw "$commit" 2>&1) ||
    ! grep -q '^\[GNUPG:\] GOODSIG ' <<<"$status" || ! grep -q "^\[GNUPG:\] VALIDSIG .* $KEY\$" <<<"$status"; then
    die "Commit $commit in $dir has no good signature by the edition's key, $KEY. Nothing in it was built."
  fi
}

# check_signed stops unless what is checked out in a repository is, whole, a
# commit signed by the edition's key.
check_signed() {
  local dir=$1 changes
  check_commit "$dir" HEAD

  changes=$(git -C "$dir" status --porcelain)
  if [[ -n $changes ]]; then
    die "$dir has changes that are in no signed commit. Nothing in it was built."
  fi
}

smartsocket_ready() {
  local unit
  [[ -x $HOME/.local/bin/smartsocket && -x $HOME/.local/bin/pinentry-smart ]] || return 1
  for unit in smartsocket-gpg.socket smartsocket-ssh.socket; do
    systemctl --user is-enabled --quiet "$unit" && systemctl --user is-active --quiet "$unit" || return 1
  done
}

install_smartsocket() {
  if [[ ! -e $SMARTSOCKET ]]; then
    say "Cloning smartsocket, which finds the YubiKey here or on the machine you came from."
    git clone https://github.com/lkingland/smartsocket "$SMARTSOCKET"
  fi

  if ! smartsocket_ready; then
    check_signed "$SMARTSOCKET"
    say "Building and enabling smartsocket."
    show_run make -C "$SMARTSOCKET" install enable
  fi
}

clone_repos() {
  if [[ ! -e $ONSEN ]]; then
    say "Cloning the edition."
    jj git clone --colocate https://github.com/lkingland/onsen "$ONSEN"
  fi

  if ! git -C "$ONSEN" remote get-url upstream >/dev/null 2>&1; then
    jj -R "$ONSEN" git remote add upstream https://github.com/omacom/omarchy
  fi

  if [[ ! -e $PKGBUILDS ]]; then
    say "Cloning upstream's PKGBUILDs."
    git clone https://github.com/omacom-io/omarchy-pkgs "$PKGBUILDS"
  fi
}

install_onsen() {
  # On every run, the binary there or not: the first update builds onsen, and
  # the packages, from master again.
  check_signed "$ONSEN"
  check_commit "$ONSEN" refs/heads/master

  if ! command -v omarchy-hw-platform >/dev/null; then
    die "This Omarchy has no omarchy-hw-platform, which onsen asks for the platform. Copy the edition's and run this again; remove the copy once the first update has installed the package's:
    install -Dm755 $ONSEN/bin/omarchy-hw-platform ~/.local/bin/omarchy-hw-platform"
  fi

  if [[ ! -x $HOME/go/bin/onsen ]]; then
    say "Building onsen."
    GOBIN=$HOME/go/bin go -C "$ONSEN" install ./cmd/onsen
  fi
}

# remind_identity says, when this machine's identity is not here, what a
# machine being rebuilt needs first. It fails when there is nothing to say.
remind_identity() {
  local dir
  dir="$HOME/state/identity/$(</etc/hostname)"
  [[ ! -e $dir ]] || return 1
  say "There is no $dir. A new machine has none. A machine being rebuilt must have it copied back before its first update, or it gets a new identity; this script does not do that."
}

main() {
  local update=true arg
  for arg in "$@"; do
    case $arg in
      --no-update) update=false ;;
      *) die "Usage: bash bootstrap.sh [--no-update]" ;;
    esac
  done

  check_machine
  install_packages
  import_key
  install_smartsocket
  clone_repos
  install_onsen

  if [[ $update == "false" ]]; then
    remind_identity || true
    say "Ready. To see what the first update would do, changing nothing: ~/go/bin/onsen update --check"
  else
    if remind_identity; then
      echo "    Enter to go on, Ctrl-C to stop."
      read -r || true
    fi
    say "Running the first onsen update. It stops by itself, before changing anything, if this machine holds what the edition does not declare."
    "$HOME/go/bin/onsen" update
  fi
}

main "$@"
