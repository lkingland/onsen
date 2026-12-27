<p align="center">
  <img src="docs/onsen-logo.svg" alt="Omarchy: Onsen Edition. The hot-spring sign and the word ONSEN in glowing pixel blocks, above 温泉." width="100%">
</p>

**Omarchy Quattro, drawn hot and quiet.** Onsen is a personal edition of [Omarchy](https://omarchy.org), DHH's beautiful, fun & agentic Linux distribution. It keeps upstream's desktop and adds a hardware-key workflow, a two-monitor desk, a laptop to match, and a home for a fleet of coding agents. One command keeps it all rebased onto upstream.

> **Inspiration for your own agent, not a template to clone.** Onsen is one person's machines, a desk and a laptop, written down in full. It isn't meant to be cloned and edited line by line. Point your own agent at this repository, tell it which ideas you like, and let it build them into your setup in its own way. The [In depth](#in-depth) section is written for exactly that reader.

**Pairs with [onsen-matrix](https://github.com/lkingland/onsen-matrix),** the edition's screensaver. It renders the Matrix's rain as a 3D space you walk through: columns of the Lotus Sutra fall near and far across every display, and it ends the instant you touch anything. On Onsen it is the Screensaver entry in the Super+Esc menu under System. The stock ASCII screensaver is the Builtin Screensaver entry.

**Built on [smartsocket](https://github.com/lkingland/smartsocket)** for the YubiKey. Every SSH login and every Git and Jujutsu signature here comes from the card, and smartsocket is what makes that painless. It sits in front of the standard gpg-agent and ssh-agent sockets and sends each request to wherever a usable key actually is: the card plugged into this machine, or one forwarded over SSH from the machine you are sitting at. PIN prompts come back to your own screen, so signing works the same at the desk or three hops away.

## At a glance

**One command keeps it current**
- `onsen update` brings a machine current: the lead rebases the edition onto upstream Quattro, builds, signs and installs it, and pushes it; every other machine builds and installs what the lead pushed.
- It stops before it overwrites anything you changed by hand.
- A rebuilt machine comes back as itself, with the same tailnet node, SSH host keys, Syncthing device and Bluetooth pairings.
- `onsen diff` and `onsen identity` show exactly where a machine stands.

**Every key lives on a YubiKey**
- SSH, Git and Jujutsu authenticate and sign from the card.
- SSH in works over the tailnet only, with keys only and no root.
- The PIN prompt follows you to whichever machine you are sitting at.

**A desktop built for two big screens**
- Super + number reaches the focused monitor's own workspaces.
- The bar rests hidden on the bottom edge and never moves a window.
- HJKL moves focus everywhere, and the trackpad is tuned.
- Bluetooth keyboards and trackpads reconnect on their own.
- The Hamr agent fleet comes back on its own after every boot, with or without a desktop.
- A JetKVM shows up as just another monitor.

**A terminal that gets out of the way**
- The Onsen tmux: a two-line status bar, quick session jumps, one key to a blocked agent.
- Bash with atuin history. Tokens come from Bitwarden when a command runs and are never stored.
- Shift+Enter reaches an agent as a newline through foot and tmux.

**Neovim, kept honest**
- Omarchy's LazyVim config byte for byte, with our plugins beside it.
- Plugin versions are pinned, and an update shows up as drift.

**Ready for an agent fleet**
- Claude Code is the default agent, and voxtype does dictation.
- oomd is masked, so one out-of-memory kill never takes every pane with it.
- A local embedder runs on the CPU and leaves the GPU idle.

## Getting started

To run the edition as it is:

1. Install stock Omarchy Quattro.
2. On the lead, make the machine's host file with `onsen host new <name>`, then run `onsen update`, which pushes it.
3. With the YubiKey inserted, download `bootstrap.sh` from this repo and run it with `--no-update`. Read what `onsen update --check` names, then run `onsen update`.
4. Reboot when it offers, then run `onsen update` once more. The second run finds no drift.

The commands, and what the script does step by step, are under [Bringing a machine onto the edition](#bringing-a-machine-onto-the-edition).

---

## In depth

This section is written for agents and for anyone who wants the whole story. The fork is Omarchy Quattro with the changes below written into the files it ships. Hypr loads `default/hypr/` from this tree, then the `~/.config/hypr/` overrides, which stay as Quattro ships them apart from the monitor scale, mode, and placement direction. The other config under `config/` ships through `/etc/skel` and is copied onto the home. Each item below is one commit on top of Quattro, in order.

### `onsen update`

`onsen` is this fork's own command, a Go program (`cmd/onsen`, its parts under `internal/`). Install it from the checkout with `go install ./cmd/onsen`; it lands in `~/go/bin`, which the session PATH carries. From then on `onsen update` keeps it current: when a rebase changes its source, it builds itself, checks that the build starts, installs it, and finishes the run as the new build. A build that fails leaves the installed one in place, and the run carries on and reports it.

The other verbs:
- `onsen` alone will show the machine's status (for now it prints where to go instead).
- `onsen update --check` runs only the drift check below, reports the fork's state and says what a run would fetch, build and push, changing nothing.
- `onsen diff` shows, as diffs, every shipped file whose live copy differs from the edition's, the files on `default/onsen/drift-ignore` included, and names the local files below an ignored path. That is the drift the check does not stop on, which an app rewrote and a rebuild would lose, so a change worth keeping can be carried into the fork by hand (`--ignored` for those alone, `--names` without the diffs).
- `onsen identity` shows the machine's identity files beside their copies.
- `onsen compose` shows what this machine's layers make of the fork (below).
- `onsen host new <name>` makes a new machine's host file, on the lead (below).

**What stops a run before it changes anything.** `onsen update` stops first if any config in `~/.config`, `~/.gnupg`, or `~/.ssh` that the edition ships:
- has been edited by hand (an edit that matches the checkout's copy is a change committed and not yet shipped, so committing drift clears it);
- has a new file beside it in a directory the edition ships into, unless the checkout ships it as it is here (`default/onsen/drift-ignore` lists the paths apps write themselves);
- or sits below a directory that is a link (it never writes through one).

It also stops if a package is explicitly installed that neither Quattro's install lists, nor `default/onsen/packages`, nor a layer's `packages` declares. Stock `omarchy` and `omarchy-settings` are allowed, since the same run replaces them.

**What a run does, in order.** The lead ends its run by pushing `master`, just before the reboot is offered.
1. On the lead, rebases these commits onto upstream Quattro (they are pushed, so jj would call them immutable; the rebase overrides that) and stops on a conflict. On any other machine, moves the checkout to `origin`'s commit instead, and does it before the checks above ([The lead and its followers](#the-lead-and-its-followers)).
2. Pulls upstream's PKGBUILDs and shows, as patches, what changed under `pkgbuilds/omarchy-nvim` since the last run. That is the Neovim config this edition carries a copy of in `config/nvim`, so an idea there is copied over by hand or left, never merged.
3. Builds `omarchy-dev` and `omarchy-settings-dev` from this tree with upstream's PKGBUILDs (`~/src/kingland.io/omarchy-pkgs`), signs them with the YubiKey, and publishes them to the local `[onsen]` repository at `/var/lib/omarchy-onsen`. `[onsen]` is kept the first repository, since `[omarchy]` carries packages with the same names.
4. Removes the packages the edition takes away and runs the stock `omarchy update` unattended.
5. Installs the declared packages that are missing: repository ones with pacman, `aur:` ones with yay. A `local:` one is built by hand from its own checkout, so it is only named when missing.
6. Keeps the machine's identity files in step with their copies under `~/state/identity/<host>`: the tailnet node key, the SSH host keys, the Syncthing device, the Bluetooth pairings, and the touch-to-sudo enrolment. Live wins and the copy is refreshed from it; on a fresh install a copy fills what is missing, so a rebuilt machine comes back as itself. An update never touches another machine's directory. Copies from before there was one per host, directly under `~/state/identity`, are moved into it once, and only if the SSH host public keys among them are this machine's.
7. Copies the config files the new `/etc/skel` ships into `~/.config`, `~/.gnupg`, and `~/.ssh`, removing any it stopped shipping that are unchanged, and a directory that leaves empty.
8. Enables the services `default/onsen/services` and the layers' declare, after the copy so a unit the config ships is in place first. One already enabled but not running is started, since a user unit whose start condition failed at login stays dead until then.
9. Offers a reboot last, if the update needs one.

**How it behaves.**
- A file it replaces that matched neither the last run nor the edition (on a machine's first run, any file it replaces) is kept under `~/.local/state/omarchy/onsen-replaced/`.
- A declared package that will not install or a service that will not start does not stop the run: it finishes, names the problem, and exits non-zero.
- Ctrl-C lets the running program finish its own cleanup and stops before the next.
- Only one update runs at a time.
- sudo is asked for once, up front, and kept fresh for the whole run, so a prompt never lands mid-step and times out; once the wheel rule is in, it never asks.
- It never runs `omarchy-reinstall-configs`, because `/etc/skel` also marks every migration done.

### Layers: one fork, a machine each

Every machine is composed from the same tree in layers, applied in order: the base (the tree as it is), its platform, the features its host switches on, and the host's own layer. They live under `onsen/`, which upstream never touches, so a rebase never conflicts there:

```
onsen/platforms/<platform>/{packages,services,drift-ignore,tree/}
onsen/features/<name>/{about,packages,services,drift-ignore,tree/}
onsen/hosts/<name>/{host,packages,services,drift-ignore,tree/}
```

- **The host** is `/etc/hostname`, matched against `onsen/hosts/` (`--host` names another to look at, on `compose`, `diff`, `identity` and `update --check`; an update, and `identity --capture`, refuse any name but the machine's own). The platform is `omarchy-hw-platform`'s answer.
- **The host file** (`onsen/hosts/<name>/host`) is in the format of `default/onsen/services`: `#` comments, a `lead` line for the machine that rebases and pushes, and a `feature <name>` line for each feature, in the order they apply. A feature's `about` is one line saying what it is.
- **A new machine's host file** is made on the lead, before the machine has the edition: `onsen host new <name>` lists the features, asks which to switch on (`--feature` answers instead), writes the file, shows what the machine will get (`--platform` for another platform's), and commits that one file. `master` moves to the commit when the working copy sits directly on it. It refuses to run anywhere but the lead, because a commit made on another machine has no way into the fork.
- **The platform** decides three things besides its layer. The package check allows the names on Quattro's install lists for it (on x86 the base, x86-only and hardware lists; on ARM what `omarchy-pkg-defaults` prints, plus ARM's hardware list). The first run writes pacman's edge configuration from upstream's directory for it (`default/pacman` on x86, `default/pacman/aarch64` and `default/pacman/aarch64-apple` on ARM), each of which carries the `[onsen]` section, edited in place so a rebase merges upstream's changes to it. And a declared package that no repository of it has is named, with the layer and file that declare it, before any missing declared package is installed. A platform onsen does not know stops the run.
- **Lists add up.** Each layer's `packages`, `services` and `drift-ignore` add to the base's in `default/onsen/`, and a list named `<list>.<platform>` (`packages.aarch64`) is read only on that platform. For packages a later layer wins: `-name` takes away what an earlier layer declared, and a declaration brings back what an earlier one took away.
- **Files replace whole.** A layer's `tree/` mirrors the repo root; a file there replaces the same path from an earlier layer, whole. A tree may not hold `onsen/`, `default/onsen/` or `install/`: the lists are read from the base alone, so `onsen compose` and the build refuse a layer that carries a copy. The packages are built from this composition, and it carries no layer directories, so no machine's package holds another's details. Since a replaced file never conflicts in a rebase, `onsen update` shows upstream's changes to it after each fetch.
- **Load points split a shared file.** Three config files load every file in a directory of their own, in name order, so a layer adds its lines from a file there and the base names no layer: `~/.config/hypr/layers/*.lua` (from `config/hypr/hyprland.lua`), `~/.config/tmux/layers/*.conf` (from `config/tmux/tmux.conf`, after its own options and keys, so a layer's file can replace one) and `~/.config/bash/layers/*` (from `config/bash/rc`). A missing or empty directory loads nothing. A file with an error is named by the program that reads it, and the rest still load. They are shipped config like any other: switching a layer off makes the next run remove its file, and the directory if that empties it; a file edited by hand stays, is still loaded, and is drift that stops every run until it is gone.
- **`onsen compose`** prints the composition: the layers, the declared packages, removals, services and drift-ignore lines, and every path a layer replaces. `--out <dir>` writes the composed tree instead, `--commit <rev>` reads everything from that commit rather than the working copy, and `--platform` looks at another platform's from here.
- **No secrets.** The repository is public, and a layer is where a machine's own details go. `go test ./internal/secrets` reads everything under `onsen/`, the trees included, and fails on private keys, the common token shapes, and long random values given to a name like password or token, naming the file and line and never the value. `internal/secrets/allow` lets one finding pass, with a reason. The GitHub workflows run neither this nor the other Go tests: they run where a change is reviewed.

### The lead and its followers

One machine leads: the one whose host file says `lead`. Only it rebases onto upstream, so there is one `master`, and what the others install has been built and run once already.

- **The lead's `onsen update`** first looks at `origin`, before fetching anything from it, and stops if it holds commits this checkout does not know, because the rebase and the push would discard them. (After a rebase that was not pushed, `origin` still holds the old versions of our own commits. jj remembers those, so they stop nothing.) It also stops on any commit of ours without the edition key's signature, since the rebase signs what it rewrites. It then does the whole update, and when that ends with no problem it pushes `master`: exactly the commit it installed, signed, and with every commit's layers scanned for secrets, and only if every machine's host file can be read. A push jj refuses because `origin` moved meanwhile is reported and not forced. Nothing is pushed after a stop or a problem.
- **A follower's `onsen update`** looks at `origin` and never at upstream. It moves its checkout to `master@origin` once that commit is shown to carry a good signature by the edition's key, and builds it. It does this before the drift check, since what settles a follower's drift is a commit made on the lead. It stops, moving nothing, on commits made in its own checkout (`--local` builds those on `master`, on that machine alone), on a commit without that signature, and when `origin` has gone back to an earlier commit, which it tells by the time the commit was made: every `master` the lead ever published stays signed. What it cannot tell is a commit the key signed later than the one it is on and the lead never made `master`, such as unfinished work pushed under another name.
- **`onsen update --check`** asks both remotes, moves nothing, and says which kind a machine is, how far it is behind, and what a run would push or build.
- Every machine still builds and signs its own packages, so an update needs the card on any of them. Upstream's `omarchy-pkgs` is not pinned: a follower builds with the PKGBUILDs it pulls that day.

### Bringing a machine onto the edition

In this order, for a new machine:

1. **On the lead,** `onsen host new <name>`: the machine's host file, with its features. Anything else of its own goes in `onsen/hosts/<name>` now or later.
2. **On the lead,** `onsen update`, which pushes it.
3. **On the machine,** a fresh install of stock Quattro with that hostname, with the YubiKey inserted, and stopping short of the first update:

   ```
   curl -fsSLO https://raw.githubusercontent.com/lkingland/onsen/master/bootstrap.sh
   bash bootstrap.sh --no-update
   ```
4. **Read what it would do:** `~/go/bin/onsen update --check` changes nothing. It names each of stock's config files changed, removed or added to by hand, and each installed package no list declares; an update stops on the same ones until each is in the fork or undone. A file stock does not ship and the edition does, such as `~/.ssh/config`, is not named: the update replaces it and keeps the old copy.
5. **Then** `~/go/bin/onsen update`, and the reboot it offers.

Without `--no-update`, the script goes on into the first update by itself. It does the following, on x86 and ARM alike. A step already done is skipped, so it can be run again:
1. Installs `pcsclite`, `ccid`, `jujutsu`, and `go`; enables `pcscd.socket`.
2. Imports the signing key's public half from GitHub (the card has no key URL). The script names the key by its full fingerprint.
3. Builds and enables smartsocket from its own repo, which provides `pinentry-smart`.
4. Clones this repo colocated as `~/src/kingland.io/onsen`, with the `upstream` remote, and upstream's `omarchy-pkgs` beside it.
5. Installs `onsen` and runs the first `onsen update`. The PATH line that finds `~/go/bin` ships with that first run and takes effect at the next login.

It builds nothing from smartsocket's checkout or this one unless the commit is signed by that key and the checkout is unchanged, and it checks this one on every run. The script stops, before installing anything, when no card answers.

Stock 4.0.4 ships no `omarchy-hw-platform`, which `onsen` asks for the platform before the fork's package provides it. There the script stops after cloning and prints the command that copies the edition's into `~/.local/bin`. Remove the copy after the first update.

Accept the reboot the update offers and run it once more; the second run should find no drift.

A machine being rebuilt first copies its `~/state` (and the other home folders) back from cumulus, so that `onsen update` restores its identity before it enables tailscale and Syncthing. `bootstrap.sh` says so, and waits, when that directory is not there. A new machine has no directory under `~/state/identity`, so its first run restores nothing and its second captures its identity.

### System

- **oomd.** Masked, because the agent fleet lives in `app.slice` and one oomd kill there ends every pane. Migration `1791858700`.
- **Sudo.** Wheel needs no password for sudo, and sudo keeps `SSH_AUTH_SOCK`. File: `onsen/features/sudo/tree/etc/sudoers.d/50-onsen-agent-sudo`, the sudo feature, which aurora and nimbus both take. Migration `1791858701` retires the hand-made `ssh-nopasswd` once this file is in place.
- **DNS.** Cloudflare over TLS (opportunistic), Quad9 as the fallback. File: `etc/systemd/resolved.conf.d/50-onsen-dns.conf`.
- **Podman.** The rootless Podman API socket runs as a user service, declared in the dev feature's list (`onsen/features/dev/services`). Sunshine stays installed, and it is not started at login or by an update.
- **Gaming: ntsync.** `onsen/features/gaming/tree/etc/modules-load.d/onsen-ntsync.conf` loads the kernel's ntsync module at boot, so Proton can use `/dev/ntsync` for Windows' NT synchronization primitives. The device is world read-write; no udev rule.
- **Ollama.** The hamr-memory embedder runs on the CPU: `onsen/features/hamr/tree/etc/systemd/system/ollama.service.d/cpu-embedder.conf` hides the GPU from the unit, because on ROCm the loaded model holds the card at 100% and about 90 W while idle. `ollama.service` is a declared service.
- **Bluetooth input.** Trusted, paired keyboards and trackpads are paged at login and for the rest of the session by `omarchy-bluetooth-reconnect`, a user unit in `onsen/hosts/aurora/tree/config/systemd/user` enabled as a declared service, since bluez retries only audio profiles. Audio devices are left alone. The TP-Link UB500 dongle is kept out of USB autosuspend (`onsen/hosts/aurora/tree/etc/modprobe.d/bluetooth.conf`), which otherwise dropped the Magic Trackpad's link every half minute. The trackpad's link is also kept out of sniff mode (`onsen/hosts/aurora/tree/etc/udev/rules.d/70-onsen-bluetooth-link-policy.rules` runs `omarchy-bluetooth-link-policy` as the HID device appears), because on this dongle a link in sniff mode carries no input until the host wakes it, while bluez still reports it connected. Migration `1792891069` retires the hand-made autosuspend files and sets the policy on a trackpad already connected. Two earlier fixes for the same symptom were misdiagnoses and are gone: disabling enhanced retransmission (the HID channels never used it) and a udev rule forcing the controller connectable (the kernel pages for trusted devices in its accept list by itself, and the rule hung udev at boot).
- **The Hamr fleet after a reboot.** `hamr.service`, a user unit in `onsen/features/hamr/tree/config/systemd/user` enabled as a declared service, runs `hamr-spawn resurrect --all` when the user manager starts. Linger (`loginctl enable-linger drekar`, set once by hand; it is system state the fork cannot ship) starts the user manager at boot, so the fleet is up after the disk unlock with no login and no desktop, ready for `tmux att -t hamr` locally or over SSH. Nothing in it needs a display: the agents are TUIs in tmux, and the YubiKey answers on the gpg-agent SSH socket. It runs through an interactive login shell, because the agents inherit the tmux server's environment and `.bashrc` sets `SSH_AUTH_SOCK` and mise's hook only for interactive shells. `KillMode=process` keeps a stop of the unit from ending the tmux server it started. Instances already alive are skipped, so running it again does nothing.
- **Agent and dictation.** `onsen/features/apps/tree/config/omarchy/defaults/agent` is claude and `onsen/features/dictation/tree/config/omarchy/defaults/dictation` is voxtype (stock ships superwhisper), the files Omarchy's setup writes, so a fresh install starts with both set. `config/omarchy/defaults/qconsole` has the Quake console start that agent (stock starts a terminal on a new install). It is in the base because upstream's migration `1798327487` writes it on every machine that lacks it, and a file the edition does not ship stops `onsen update`.

### Keys

- **Config reset.** `omarchy-reinstall-configs` replays a copy of `/etc/skel` with `~/.ssh` and `~/.gnupg` removed. Those trees are `onsen update`'s to keep, with a record of what it wrote; the replay has none and would clobber.
- **SSH out.** `~/.ssh/config` ships from `etc/skel/.ssh/config`, and `onsen update` keeps it current as it does `~/.config`. GitHub and gitea pin `IdentityAgent` to smartsocket's socket at the standard gpg-agent path, so a session that arrived with a forwarded agent still offers the card key and not the first key of the agent it brought. `Host *` is last, so the tighter stratus keepalives win. `~/.ssh/config.d/*.conf` is included first and never managed.
- **GnuPG.** `pinentry-smart` sends the PIN prompt to the machine an SSH session came from, when that session forwards its pinentry socket, and otherwise uses `PINENTRY_SMART_FALLBACK` (`/usr/bin/pinentry`, Arch's chooser, which picks the themed `pinentry-gnome3` on this desktop; set by the gpg-agent-local drop-in `config/systemd/user/gpg-agent-local.service.d/10-pinentry-fallback.conf`, which ships with `~/.config`). scdaemon uses pcscd and disables PIV so the PIN stays cached; the PIN cache is a day. The confs ship in `/etc/skel/.gnupg`, and `onsen update` manages `~/.gnupg` and `~/.ssh` exactly as it manages `~/.config`.
- **pcscd.** The wheel rule for pcscd is package-owned at `etc/polkit-1/rules.d/99-pcscd-wheel.rules`. `pcsclite` and `ccid` are declared packages and `pcscd.socket` a declared service; smartsocket (`pinentry-smart`) is built from its own repo.
- **Git and Jujutsu.** Both sign with OpenPGP subkey `7DB461E762F282F9` on the YubiKey, under the same name and email. Git's `defaultBranch` is `main`. Jujutsu keeps git-style diffs through delta, and runs difftastic as `jj ds` and `jj dd`. Files: `config/git/config`, `config/jj/config.toml`.
- **SSH in.** Keys only, no root, and only over the tailnet. `onsen/features/ssh-in/tree/etc/ssh/sshd_config.d/50-onsen.conf` turns off passwords and keeps `StreamLocalBindUnlink yes`, so a client that forwards its gpg-agent socket can do so again after a dropped session. The one key let in is the YubiKey's: `onsen/features/ssh-in/tree/etc/skel/.ssh/authorized_keys` ships as `~/.ssh/authorized_keys`, managed like the rest of `~/.ssh`, so a key added by hand is drift. Migration `1791830300` enables sshd and lets 22/tcp and mosh (60000-61000/udp, declared in `default/onsen/packages`) in on `tailscale0` only; stock `omarchy-setup-security-sshd` would open 22 on every interface.

### Hyprland

Keys, input, and gestures sit in the user override files stock provides, `config/hypr/bindings.lua` and `input.lua`, so `default/hypr` stays upstream's. Thunderbird's window rules are the apps feature's (`onsen/features/apps/tree/config/hypr/layers/apps.lua`), the JetKVM's keyboard is aurora's (`onsen/hosts/aurora/tree/config/hypr/layers/aurora.lua`), and Caps Lock and Control are swapped on a laptop's built-in keyboard by the laptop feature (`onsen/features/laptop/tree/config/hypr/layers/laptop.lua`), which lists each by name.

- **Workspaces and monitors.** Each monitor has workspaces 1-10 of its own, as upstream ships it (`default/hypr/monitor-workspaces.lua`), so Super + number is a workspace on the focused monitor. Super + Ctrl + number focuses monitor N (stock opens the bar's Nth panel; the letter binds for the panels stay).
- **Keys.** HJKL focuses and Shift+HJKL moves the window. Togglesplit is Ctrl+J and the keybindings menu is Shift+Ctrl+K. Q is the previous workspace on the focused monitor and E the next, like upstream's Super + Tab, and W still closes. The workspace-layout cycle, including its floating mode, has no key: L is focus-right. Ctrl+K stays Herdr and Ctrl+L the lock. Compose is Right Alt and key repeat is 40/200.
- **Trackpad.** Natural scroll, two-finger click, scroll factor 0.4, drag-lock in libinput's timeout mode, and tap-and-drag. A trackpad swipe keeps going past the end workspaces.
- **Borders and gaps.** Outer gap 5 (the LG TVs clip their edges), inner gap 3, no border and no rounding. The 6 px seam is what lets a drag on it resize, and Super + Ctrl + a left-drag resizes from anywhere in a window.
- **Display.** The desk is a 42" 4K at scale 1.25, and GDK scale stays 2. `onsen/hosts/aurora/tree/config/hypr/monitors.lua` alone sets every monitor (`omarchy_monitor_panel_settings = false`, upstream's switch): the LG TVs report the same make, model and serial, so the top bar's monitor panel can't tell them apart, and the connector in that file is the only stable handle. A panel change lasts until Hyprland reloads.
- Files: `default/hypr/bindings/tiling.lua`, `default/hypr/bindings/utilities.lua`, `default/hypr/input.lua`, `default/hypr/looknfeel.lua`, `onsen/hosts/aurora/tree/config/hypr/monitors.lua`.

**The bar.** It sits on the bottom edge and overlays, so it never reserves a strip and showing or hiding it never moves tiled windows.
- Each bar shows its own monitor's workspaces, numbered 1-10. That is upstream's widget now; the fork patched it until upstream gave every monitor its own workspaces.
- It starts hidden (`bar-off`, created once by migration `1791797200`), and resting the pointer on the bottom edge brings it back until the pointer leaves it. A compositor timer in `config/hypr/looknfeel.lua` polls the pointer, since Hyprland raises no event for pointer motion; a bar shown by hand is left alone.
- Its edge, overlay, and background are applied once by migration `1792042330`: the edition ships `config/omarchy/shell.json`, but Omarchy's first login writes one before the edition's copy can seed it.
- Super+Shift+Space shows or hides it, and upstream keeps that choice across login. When it is shown it may cover tmux.
- Files: `config/omarchy/shell.json`, `shell/plugins/bar/Bar.qml` (the `overlay` property).

**JetKVM.** The KVM's screen on the second DisplayPort output is a 1080p monitor at scale 1, placed to the left like any later output and matched by description (`onsen/hosts/aurora/tree/config/hypr/monitors.lua`). Its absolute pointer is narrowed to that screen's share of the layout by a libinput calibration matrix (`onsen/hosts/aurora/tree/etc/udev/rules.d/71-onsen-jetkvm-pointer.rules`), since Hyprland binds only tablets and touchscreens to an output. On its keyboard left Alt is Super (`onsen/hosts/aurora/tree/config/hypr/layers/aurora.lua`), because a Mac client keeps Command for itself.

**reSpeaker XVF3800.** The 4-mic array at the desk is the agents' audio channel. The logged-in desktop user can reach its USB control interface without sudo (`onsen/hosts/aurora/tree/etc/udev/rules.d/62-onsen-respeaker-xvf3800.rules`, uaccess). That grant also covers the device's settings writes and firmware update. Migration `1798034584` retires the hand-made copy installed on 2026-12-23. The record is in the wiki, Present/I12E/ReSpeaker-XVF3800.

**Look.** A 5 px outer gap (`config/hypr/looknfeel.lua`), because the LG TVs' edges do not land exactly on the panel's and a flush window loses its border there. A lone window keeps its border, since on two desks the active border is what says which monitor has focus. The inner gap is stock.

### Branding

The screensaver banner spells the machine's owner, not Omarchy. It is `logo.txt`: the settings package installs that over `/etc/skel/.config/omarchy/branding/screensaver.txt` after it copies `config/`, so the copy under `config/omarchy/branding/` is the same text, kept for the drift check, which reads the checkout's `config/`.

### Screensaver

The Onsen Matrix screensaver ([onsen-matrix](https://github.com/lkingland/onsen-matrix), its own repo and package) is the Screensaver entry in the Super+Esc menu under System. The stock ASCII screensaver is a separate entry, Builtin Screensaver. Matrix takes every display it is given, and any key or pointer movement ends it. It is pinned to the LG TVs by make and model (`--outputs 'desc:LG Electronics'`), so the JetKVM's virtual display stays out whichever connector it lands on: a 60 Hz display in the set would pace every window at 60. If `onsen-matrix` is not installed, both fall back to the stock launcher. Idle starts it too, through `omarchy-launch-screensaver` with no arguments, but never over the lock; `force` runs the screensaver chosen in upstream's picker (Appearance > Screensaver, Terminal Effects by default). The picker runs only QML screensavers, so Onsen Matrix stays ahead of it in the launcher rather than in its list. File: `config/omarchy/extensions/omarchy-menu.jsonc` and `bin/omarchy-launch-screensaver`.

### Web apps

SoundCloud has no desktop client, so it is a web app like stock's X and YouTube: `onsen/features/apps/tree/applications/SoundCloud.desktop` opens it in the browser's app mode (its own window and icon; playback reaches the media widget and keys over MPRIS), with the icon under `applications/icons/`, which the settings package installs into the hicolor theme.

### Tmux

Quattro's prefix, splits, history, and truecolor stay. Added:
- OSC 8 hyperlinks, the Onsen two-line status bar on the bottom, and stable window names.
- Session jumps on `f` / `F` / `s`, and `prefix+l` back to the last session.
- `prefix+Tab` next window (`prefix+Shift+Tab` previous), and saving window order on move.
- Shift+Enter delivered as Alt+Enter so Grok can take a newline.
- `prefix+C-k` kills the session, and `prefix+a` jumps to a blocked agent.
- Vim `HJKL` pane swap.

Files: `config/tmux/tmux.conf`, `sessions-menu`, `sessions-ordered`, and for the fleet's part (`prefix+a`, the status segment, the agent state in the pills, and saving window order) `onsen/features/hamr/tree/config/tmux/layers/hamr.conf`. `session-order.example` is the pin-list template; the live `session-order` stays on the machine. TPM, tmux-sensible, and vim-tmux-navigator are named in the config; migration `1791972926` clones TPM and installs them once, and the navigator takes `C-l`.

### Terminals

Foot: Shift+Return sends Alt+Return (ESC CR), which tmux hands to Grok as a newline. File: `config/foot/foot.ini`.

### Env

- `~/.local/bin` and `~/go/bin` are on the PATH for the whole session: `config/uwsm/default` for the session itself (uwsm exports the environment it computes over environment.d's), `config/environment.d/path.conf` for the user services that start before it.
- `CLAUDE_CONFIG_DIR` points Claude Code at `~/state/claude`, so its config and `.claude.json` live with the other runtime data.
- Files: `config/environment.d/path.conf`, `onsen/features/hamr/tree/config/environment.d/claude.conf`.

### Shell

Bash, as stock. The edition's config is `config/bash/rc`, sourced from `~/.bashrc` (migration `1791972923` adds the line once; the shipped `.bashrc` stays stock), and `~/.config/bash/rc.d/*` is sourced last so a theme can add its colors. It carries:
- the aliases and functions: git, eza, systemd, the clipboard, media, a directory stack on `c` and `o`, and `poweroff`, `reboot`, and `shutdown` that ask for the hostname first;
- atuin as the history, through `bash-preexec`;
- the fleet's aliases (`h`, `hd`, `hp`, `hs`, `ht`), on a machine with the hamr feature: `onsen/features/hamr/tree/config/bash/layers/hamr`;
- the Android SDK's variables and PATH, on a machine with the android feature: `onsen/features/android/tree/config/bash/layers/android`;
- the Bitwarden, Jira, and Linode wrappers in `onsen/features/dev/tree/config/bash/tools`. None holds a secret; tokens are read from Bitwarden when a command runs.

`c`, `cx`, `o`, `ga`, and `gd` replace Omarchy's. Its `h` (herdr) is dropped, and is `hamr` with the hamr feature. `config/atuin` is atuin's settings; its history lives in `~/state`.

### Neovim

`config/nvim` is Omarchy's Neovim config, the LazyVim starter plus the overlay in `omarchy-pkgs/pkgbuilds/omarchy-nvim`, byte for byte, with the operator's setup added beside it, so an upstream change there is a copy here and not a merge.
- The additions are the plugin specs under `lua/plugins`, `plugin/after/onsen-options.lua` and `onsen-keymaps.lua` (Neovim runs `plugin/` after `init.lua`; the keymaps wait for VeryLazy so they land after LazyVim's), and the Go extra in `lazyvim.json`.
- The clipboard is Omarchy's `remote_clipboard`; format on save is on, as LazyVim ships it.
- The Onsen colorscheme, the lualine pills, and the markdown heading colours ride the palette commit.
- It ships through `/etc/skel` like the rest, so a hand edit stops `onsen update` until it is in the fork. `lazy-lock.json` is managed: a plugin update shows as drift, and committing it pins the versions.
- `lua/plugins/theme.lua` links to the current Omarchy theme's `neovim.lua`, as the stock starter does.
- Stock `omarchy-nvim` owns the same paths, so `default/onsen/packages` removes it (and declares `neovim`, which it brought), and `onsen update` first deletes any starter file left unchanged in `~/.config/nvim` that the edition does not ship.
- `EDITOR` stays Quattro's launcher, which opens nvim.

---

## The Omarchy Manual

The manual lives in [`manual/`](manual/), which is its authoritative source.

- [Welcome to Omarchy!](manual/01-welcome-to-omarchy.md)

**Installing**

- [Installing Omarchy](manual/02-getting-started.md)
- [Supported Hardware & Virtual Machines](manual/03-omarchy-on.md)
- [Dual Boot with Windows](manual/04-dual-boot-install.md)
- [Mac Support](manual/05-mac-support.md)
- [Unattended Installs](manual/06-unattended-installs.md)

**The Desktop**

- [Coming From Mac or Windows](manual/07-coming-from-mac-or-windows.md)
- [Windows & Workspaces](manual/08-navigation.md)
- [The Top Bar](manual/09-the-top-bar.md)
- [Hotkeys](manual/10-hotkeys.md)
- [Clipboard](manual/11-unified-clipboard-history.md)
- [Notifications & Notices](manual/12-notices.md)
- [Reminders](manual/13-reminders.md)
- [Screenshots & Recording](manual/14-screenshots-recording.md)
- [Text Extraction & Dictation](manual/15-text-extraction-dictation.md)
- [Toggles, Idle & the Screensaver](manual/16-toggles-idle-screensaver.md)

**Apps**

- [Installing and Removing Software](manual/17-other-packages.md)
- [Browsers](manual/18-browsers.md)
- [Web Apps](manual/19-web-apps.md)
- [Desktop Apps](manual/20-guis.md)
- [Filling Out and Signing PDFs](manual/21-filling-out-pdfs.md)
- [Commercial Apps & Services](manual/22-commercial-apps-services.md)
- [Gaming](manual/23-gaming.md)
- [Windows VM](manual/24-windows-vm.md)

**Terminal & Development**

- [Terminal](manual/25-terminal.md)
- [Prompt](manual/26-prompt.md)
- [Shell Tools](manual/27-shell-tools.md)
- [Shell Functions](manual/28-shell-functions.md)
- [Terminal Apps](manual/29-tuis.md)
- [Neovim](manual/30-neovim.md)
- [Development Tools](manual/31-development-tools.md)
- [AI Agents](manual/32-ai.md)
- [The omarchy Command](manual/33-omarchy-cli.md)

**Hardware**

- [Monitors](manual/34-monitors.md)
- [Keyboard, Mouse, Trackpad](manual/35-keyboard-mouse-trackpad.md)
- [Networking](manual/36-networking.md)
- [Power, Sleep & Hibernation](manual/37-system-sleep.md)
- [Hardware Authentication](manual/38-hardware-authentication.md)

**Making It Yours**

- [Themes](manual/39-themes.md)
- [Backgrounds](manual/40-backgrounds.md)
- [Fonts](manual/41-fonts.md)
- [Branding](manual/42-branding.md)
- [Making Your Own Theme](manual/43-making-your-own-theme.md)
- [Configuration Files (Dotfiles)](manual/44-dotfiles.md)
- [Common Tweaks](manual/45-common-tweaks.md)
- [Shell Plugins](manual/46-shell-plugins.md)

**Keeping It Safe**

- [Updates](manual/47-updates.md)
- [System Snapshots](manual/48-system-snapshots.md)
- [Security](manual/49-security.md)

**Help**

- [Troubleshooting](manual/50-troubleshooting.md)
- [FAQ](manual/51-faq.md)

## License

Omarchy is released under the [MIT License](https://opensource.org/licenses/MIT).
