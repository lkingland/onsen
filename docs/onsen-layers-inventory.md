# Onsen layers inventory (phase 2, Hamr#1233-10)

This file sorts everything the fork adds to upstream Omarchy into the layer it belongs to: the base, a platform,
a named feature, or aurora's host layer. Each row gives the reason. The plan is the wiki's Onsen-Workstations
(Layers; Features, first cut; Host layers). Phase 2's moves (Hamr#1233-2) follow these tables. Nothing here
changes a built result: it is a `docs/` file.

Corrected for phase 2 (Hamr#1233-2) with the operator's answers of 12-25 to questions 1 to 3, below. Four files
that mixed a base edit with a layer's were split by the load points (Hamr#1233-11): `config/hypr/hyprland.lua`,
`config/hypr/input.lua`, `config/tmux/tmux.conf` and `config/bash/rc`. The tables count the paths as they were
read, before the split added a file each to `apps`, `android`, `hamr` and `hosts/aurora`.

Read at `master` 42fc0a41 (2026-12-25), against `quattro@upstream`.

## Summary

Rows per layer and input. A migration counts twice, once among the paths and once in its own table. The three
`default/onsen/` lists also count twice: once as a path and once line by line.

| Layer | Paths | Package lines | Services | Drift-ignore | Migrations | All |
|---|---|---|---|---|---|---|
| `base` | 103 | 55 | 4 | 29 | 7 | **198** |
| `platforms/x86` | 0 | 7 | 0 | 0 | 0 | **7** |
| `apps` | 4 | 12 | 0 | 1 | 1 | **18** |
| `inference` | 0 | 0 | 1 | 0 | 0 | **1** |
| `dev` | 1 | 21 | 1 | 0 | 0 | **23** |
| `android` | 0 | 4 | 0 | 0 | 0 | **4** |
| `hamr` | 5 | 7 | 1 | 0 | 1 | **14** |
| `sudo` | 1 | 0 | 0 | 0 | 1 | **2** |
| `gaming` | 2 | 7 | 0 | 1 | 1 | **11** |
| `dictation` | 2 | 2 | 0 | 1 | 1 | **6** |
| `printing` | 0 | 2 | 0 | 0 | 0 | **2** |
| `ssh-in` | 2 | 0 | 0 | 0 | 1 | **3** |

Since 2026-12-27 `ssh-in` also ships `etc/skel/.ssh/authorized_keys` (the YubiKey's key alone), added after the cut and so not in the counts above.
| `hosts/aurora` | 14 | 12 | 1 | 0 | 2 | **29** |
| All | 134 | 129 | 8 | 32 | 15 | **318** |

**The base, read with nimbus in mind.** Nimbus took `apps`, `inference` and `laptop` only at the cut; since
2026-12-27 it also takes `sudo` and `ssh-in`, by the operator's word that day. Everything for
the agent fleet is in `hamr`, not base, which also means base never has to ask whether a fleet is present:
- oomd masked (passwordless sudo was here too, and is its own feature, `sudo`, since 2026-12-27);
- hamr.service, and Claude Code's config in the `state` share;
- the CPU embedder, and the tmux status segment;
- the agent harnesses, apart from Claude Code and Grok Build, which the operator wants on every workstation
  and so are `apps`.

SSH in is `ssh-in`, by the operator's answer 1. Its migration and sshd drop-in leave the base; the mosh *client*
stays in base, because nimbus uses it to reach aurora. Aurora's hardware is in `hosts/aurora`:
- the TV row and the JetKVM;
- the UB500 dongle and the Magic Trackpad;
- the reSpeaker;
- the ROCm builds;
- the sddm/uwsm/udiskie leftovers.

Where the reason for a line is a feature, the row names the feature. The gaming lines are `gaming`, and
hamr-memory's embedder is `hamr`.

**Packages with no aarch64 build** go in their layer's `packages.x86` file, the settled refinement
("platforms on a package line"): `veracrypt`, `lib32-gamemode`, `lib32-mangohud`, `spotify`, `nvtop`, `pandoc-cli`. The audit's other gaps either sit in `hosts/aurora` (the ROCm builds,
llama-cpp, lib32-vulkan-radeon) or in features nimbus does not take (`android`, nak-bin in `hamr`).

**The whole-file replacements**, which is carry (3) in the edits table. There are three:
- `config/chromium-flags.conf` (hosts/aurora): hides upstream's changes to the flags, such as a new bundled extension in that same `--load-extension` line or a Wayland flag
- `config/hypr/monitors.lua` (hosts/aurora): hides upstream's later changes to the layout file, which onsen update shows after each fetch, as for every file a layer replaces
- `config/omarchy/defaults/dictation` (dictation): hides only upstream changing its default backend, which is the very choice the layer makes

Every other edit stays in base (1), or moves through a file of the layer's own (2). The load points (2)
came with Hamr#1233-11. Each base file loads a directory, `layers/`, beside it, in name order:
- `config/hypr/hyprland.lua` loads `hypr/layers/*.lua` before `default.hypr.toggles`: the Thunderbird rules
  (`apps`) and the JetKVM keyboard line (`hosts/aurora`). The monitor layout needs none: `monitors.lua` is
  aurora's whole, so `hosts/aurora` replaces it (3).
- `config/tmux/tmux.conf` loads `tmux/layers/*.conf` after its own options and binds: `hamr`'s status segment,
  pills and binds. Its `onsen.conf` source is the theme palette's, not a load point.
- `config/bash/rc` (an added file, so no upstream text is at stake) loads `bash/layers/*`: the `android` lines.

**The cut stands.** No new feature was needed. Within it, four lines moved:
- `veracrypt`, `nvtop`, `spotify`, `pandoc-cli` and two lib32 lines are x86-only within their layer.
- `amd-ucode` is in `platforms/x86`, as the spec says, rather than aurora's host layer, as the plan says.
- `lib32-vulkan-radeon` and the ROCm builds are aurora's GPU, as the plan's host layer says.
- `ollama.service` is `inference`'s x86 list (`services.x86`), so the feature's shared lists stay empty until phase 8
  chooses nimbus's engine. Its CPU-only drop-in is `hamr`'s embedder.

**Done in phase 3 (Hamr#1233-3):** every host builds its own two packages, and `default/pacman/pacman-edge.conf`,
which carries the `[onsen]` repository, is the x86 template. `default/pacman/aarch64/pacman-edge.conf` and
`default/pacman/aarch64-apple/pacman-edge.conf` now carry it too, edited in place in the base.

## Questions

The operator answered the first three on 2026-12-25 (Hamr#1233-2's notes):

1. **`config/bash/tools` and `bitwarden-cli` in `dev`.** They are the bw, jira and linode-cli wrappers, so
   nimbus has no `bw-unlock`. *Answered:* the desktop app only on the laptop, so both stay in `dev`.
2. **Claude Code on nimbus for the operator himself.** *Answered:* yes, on every workstation, with Grok Build
   and Pi. So `claude-code`, `grok-cli` and `config/omarchy/defaults/agent` are `apps`. Pi needs no line: it is
   in upstream's base list and in Omarchy's ARM repository. `openai-codex` stays `hamr`, and so does
   `config/environment.d/claude.conf`, which points Claude Code at the `state` share nimbus does not join.
3. **Onsen Matrix.** It sits in `hosts/aurora`, with its CJK font lines, because it is pinned to aurora's LG TVs.
   The launcher and menu edits stay in base, inert without the package. *Answered:* aurora only for now.

Still open:

4. **The boot-chain lines on a Mac.** `mkinitcpio` and `linux-firmware` are in `platforms/x86` on the reading
   that a Mac's image brings its own boot chain and firmware (upstream's Apple list says so of the kernel and
   bootloader). Phase 3 should confirm this on the image. `amd-ucode` is AMD-only, so an Intel x86 host would
   need `intel-ucode` or a host line.
5. **proxy-routes in Chromium's flags.** It is a whole-file replacement in `hosts/aurora`, because the extension
   directory exists only on aurora. If proxy-routes (Hamr#842) is wanted on every desk, a feature that installs
   it could carry the flag instead, and the replacement goes.

## Paths

Every path of `jj diff --from quattro@upstream --to master --summary`, leaving out `cmd/`, `internal/`, `go.mod` and `go.sum` (134 paths). Kind: A added, M edited in place, R renamed, C copied.

| Path | Kind | Layer | Reason |
|---|---|---|---|
| `README.md` | M | base | The edition's own README. Phase 7 rewrites "one person's machine". |
| `applications/SoundCloud.desktop` | A | apps | A web app in the default browser, beside the other desktop apps. |
| `applications/icons/SoundCloud.png` | A | apps | The icon of the web app above. |
| `bin/omarchy-bluetooth-link-policy` | A | hosts/aurora | Works around the TP-Link UB500 dongle and the Magic Trackpad on aurora's desk. |
| `bin/omarchy-bluetooth-reconnect` | A | hosts/aurora | Pages the Magic Trackpad and keyboards paired to aurora. A laptop has its own built-in ones. |
| `bin/omarchy-desktop-env` | A | base | Runs a command with the session's variables. Written for the fleet's tmux (Hamr#940), but useful from any SSH or console shell, and base's omarchy SKILL.md names it. |
| `bin/omarchy-launch-screensaver` | M | base | Edited in place: see the edits table. |
| `bin/omarchy-reinstall-configs` | M | base | Edited in place: see the edits table. |
| `config/atuin/config.toml` | A | base | Shell history; the plan puts the shell and atuin in base. |
| `config/bash/rc` | A | base | The edition's bash setup. Its Android lines (ANDROID_HOME, the SDK PATH entries) are in the `android` layer's `config/bash/layers/android`, which it sources (Hamr#1233-11). |
| `config/bash/tools` | A | dev | Wrappers for bw, jira and linode-cli that read tokens from Bitwarden. They are work tooling, and their packages are in `dev`. |
| `config/chromium-flags.conf` | M | hosts/aurora | Edited in place: see the edits table. |
| `config/environment.d/claude.conf` | A | hamr | Points Claude Code at ~/state/claude, the synced state share. Nimbus does not join that share (answer 3). |
| `config/environment.d/path.conf` | A | base | Puts ~/.local/bin and ~/go/bin on the PATH of user services; Go is base. |
| `config/foot/foot.ini` | M | base | Edited in place: see the edits table. |
| `config/git/config` | M | base | Edited in place: see the edits table. |
| `config/git/ignore` | A | base | One global ignore line, harmless everywhere. |
| `config/hypr/bindings.lua` | M | base | Edited in place: see the edits table. |
| `config/hypr/hyprland.lua` | M | base | Edited in place: see the edits table. Its `apps` lines are in that layer's `config/hypr/layers/apps.lua` (Hamr#1233-11). |
| `config/hypr/input.lua` | M | base | Edited in place: see the edits table. Its JetKVM line is in hosts/aurora's `config/hypr/layers/aurora.lua` (Hamr#1233-11). |
| `config/hypr/looknfeel.lua` | M | base | Edited in place: see the edits table. |
| `config/hypr/monitors.lua` | M | hosts/aurora | Edited in place: see the edits table. It moves whole. |
| `config/jj/config.toml` | A | base | jj is base in the plan. |
| `config/llama/qwen4.ini` | A | hosts/aurora | The Qwen4 presets for llama-router: @aurora's model, sized to the 7900 XT's VRAM. |
| `config/nvim/.gitignore` | A | base | The edition's Neovim, which replaces omarchy-nvim on every machine; the plan puts nvim in base. |
| `config/nvim/.neoconf.json` | A | base | The edition's Neovim, which replaces omarchy-nvim on every machine; the plan puts nvim in base. |
| `config/nvim/LICENSE` | A | base | The edition's Neovim, which replaces omarchy-nvim on every machine; the plan puts nvim in base. |
| `config/nvim/README.md` | A | base | The edition's Neovim, which replaces omarchy-nvim on every machine; the plan puts nvim in base. |
| `config/nvim/init.lua` | A | base | The edition's Neovim, which replaces omarchy-nvim on every machine; the plan puts nvim in base. |
| `config/nvim/lazy-lock.json` | A | base | The edition's Neovim, which replaces omarchy-nvim on every machine; the plan puts nvim in base. |
| `config/nvim/lazyvim.json` | A | base | The edition's Neovim, which replaces omarchy-nvim on every machine; the plan puts nvim in base. |
| `config/nvim/lua/config/autocmds.lua` | A | base | The edition's Neovim, which replaces omarchy-nvim on every machine; the plan puts nvim in base. |
| `config/nvim/lua/config/keymaps.lua` | A | base | The edition's Neovim, which replaces omarchy-nvim on every machine; the plan puts nvim in base. |
| `config/nvim/lua/config/lazy.lua` | A | base | The edition's Neovim, which replaces omarchy-nvim on every machine; the plan puts nvim in base. |
| `config/nvim/lua/config/options.lua` | A | base | The edition's Neovim, which replaces omarchy-nvim on every machine; the plan puts nvim in base. |
| `config/nvim/lua/config/remote_clipboard.lua` | A | base | The edition's Neovim, which replaces omarchy-nvim on every machine; the plan puts nvim in base. |
| `config/nvim/lua/plugins/99.lua` | A | base | The edition's Neovim, which replaces omarchy-nvim on every machine; the plan puts nvim in base. |
| `config/nvim/lua/plugins/all-themes.lua` | A | base | The edition's Neovim, which replaces omarchy-nvim on every machine; the plan puts nvim in base. |
| `config/nvim/lua/plugins/beancount.lua` | A | base | The edition's Neovim, which replaces omarchy-nvim on every machine; the plan puts nvim in base. |
| `config/nvim/lua/plugins/blink-cmp.lua` | A | base | The edition's Neovim, which replaces omarchy-nvim on every machine; the plan puts nvim in base. |
| `config/nvim/lua/plugins/claudecode.lua` | A | base | The edition's Neovim, which replaces omarchy-nvim on every machine; the plan puts nvim in base. |
| `config/nvim/lua/plugins/dap-go.lua` | A | base | The edition's Neovim, which replaces omarchy-nvim on every machine; the plan puts nvim in base. |
| `config/nvim/lua/plugins/dap-keymaps.lua` | A | base | The edition's Neovim, which replaces omarchy-nvim on every machine; the plan puts nvim in base. |
| `config/nvim/lua/plugins/disable-news-alert.lua` | A | base | The edition's Neovim, which replaces omarchy-nvim on every machine; the plan puts nvim in base. |
| `config/nvim/lua/plugins/example.lua` | A | base | The edition's Neovim, which replaces omarchy-nvim on every machine; the plan puts nvim in base. |
| `config/nvim/lua/plugins/fff.lua` | A | base | The edition's Neovim, which replaces omarchy-nvim on every machine; the plan puts nvim in base. |
| `config/nvim/lua/plugins/harpoon.lua` | A | base | The edition's Neovim, which replaces omarchy-nvim on every machine; the plan puts nvim in base. |
| `config/nvim/lua/plugins/hydra-resize.lua` | A | base | The edition's Neovim, which replaces omarchy-nvim on every machine; the plan puts nvim in base. |
| `config/nvim/lua/plugins/jj.lua` | A | base | The edition's Neovim, which replaces omarchy-nvim on every machine; the plan puts nvim in base. |
| `config/nvim/lua/plugins/lsp-config.lua` | A | base | The edition's Neovim, which replaces omarchy-nvim on every machine; the plan puts nvim in base. |
| `config/nvim/lua/plugins/lualine-transparent.lua` | A | base | The edition's Neovim, which replaces omarchy-nvim on every machine; the plan puts nvim in base. |
| `config/nvim/lua/plugins/neo-tree-window-picker.lua` | A | base | The edition's Neovim, which replaces omarchy-nvim on every machine; the plan puts nvim in base. |
| `config/nvim/lua/plugins/obsidian.lua` | A | base | The edition's Neovim, which replaces omarchy-nvim on every machine; the plan puts nvim in base. |
| `config/nvim/lua/plugins/omarchy-theme-hotreload.lua` | A | base | The edition's Neovim, which replaces omarchy-nvim on every machine; the plan puts nvim in base. |
| `config/nvim/lua/plugins/render-markdown.lua` | A | base | The edition's Neovim, which replaces omarchy-nvim on every machine; the plan puts nvim in base. |
| `config/nvim/lua/plugins/snacks-animated-scrolling-off.lua` | A | base | The edition's Neovim, which replaces omarchy-nvim on every machine; the plan puts nvim in base. |
| `config/nvim/lua/plugins/snacks-indent.lua` | A | base | The edition's Neovim, which replaces omarchy-nvim on every machine; the plan puts nvim in base. |
| `config/nvim/lua/plugins/theme.lua` | A | base | The edition's Neovim, which replaces omarchy-nvim on every machine; the plan puts nvim in base. |
| `config/nvim/lua/plugins/tmux-navigator.lua` | A | base | The edition's Neovim, which replaces omarchy-nvim on every machine; the plan puts nvim in base. |
| `config/nvim/lua/plugins/todo-comments.lua` | A | base | The edition's Neovim, which replaces omarchy-nvim on every machine; the plan puts nvim in base. |
| `config/nvim/lua/plugins/treesitter-context.lua` | A | base | The edition's Neovim, which replaces omarchy-nvim on every machine; the plan puts nvim in base. |
| `config/nvim/lua/plugins/trouble.lua` | A | base | The edition's Neovim, which replaces omarchy-nvim on every machine; the plan puts nvim in base. |
| `config/nvim/lua/plugins/undotree.lua` | A | base | The edition's Neovim, which replaces omarchy-nvim on every machine; the plan puts nvim in base. |
| `config/nvim/lua/plugins/vcsigns.lua` | A | base | The edition's Neovim, which replaces omarchy-nvim on every machine; the plan puts nvim in base. |
| `config/nvim/lua/plugins/vim-go.lua` | A | base | The edition's Neovim, which replaces omarchy-nvim on every machine; the plan puts nvim in base. |
| `config/nvim/lua/plugins/which-key-comma.lua` | A | base | The edition's Neovim, which replaces omarchy-nvim on every machine; the plan puts nvim in base. |
| `config/nvim/plugin/after/onsen-keymaps.lua` | A | base | The edition's Neovim, which replaces omarchy-nvim on every machine; the plan puts nvim in base. |
| `config/nvim/plugin/after/onsen-options.lua` | A | base | The edition's Neovim, which replaces omarchy-nvim on every machine; the plan puts nvim in base. |
| `config/nvim/plugin/after/transparency.lua` | A | base | The edition's Neovim, which replaces omarchy-nvim on every machine; the plan puts nvim in base. |
| `config/nvim/stylua.toml` | A | base | The edition's Neovim, which replaces omarchy-nvim on every machine; the plan puts nvim in base. |
| `config/omarchy/backgrounds/tokyo-night/0-black.png` | A | base | A background for the edition's theme. |
| `config/omarchy/branding/screensaver.txt` | C | base | Copied from logo.txt: the edition's branding, shown by the stock screensaver. |
| `config/omarchy/defaults/agent` | A | apps | Selects `claude` as Omarchy's agent; it needs claude-code, which is in `apps`. |
| `config/omarchy/defaults/dictation` | M | dictation | Edited in place: see the edits table. |
| `config/omarchy/defaults/qconsole` | A | base | What the Quake console starts. Upstream's migration writes it on every machine that lacks it, whatever its layers. |
| `config/omarchy/extensions/omarchy-menu.jsonc` | M | base | Edited in place: see the edits table. |
| `config/omarchy/plugins/onsen.beacon/Beacon.qml` | A | base | The focus beacon that base bindings.lua summons when Super is held. |
| `config/omarchy/plugins/onsen.beacon/locate.py` | A | base | The focus beacon that base bindings.lua summons when Super is held. |
| `config/omarchy/plugins/onsen.beacon/manifest.json` | A | base | The focus beacon that base bindings.lua summons when Super is held. |
| `config/omarchy/shell.json` | M | base | Edited in place: see the edits table. |
| `config/omarchy/themes/tokyo-night/colors.toml` | A | base | The edition's theme colours, with no hardware in them. |
| `config/omarchy/themes/tokyo-night/neovim.lua` | A | base | The edition's theme colours, with no hardware in them. |
| `config/systemd/user/gpg-agent-local.service.d/10-pinentry-fallback.conf` | A | base | smartsocket's pinentry fallback. It goes with the YubiKey setup that every workstation has. |
| `config/systemd/user/hamr.service` | A | hamr | Brings the agent fleet back after boot. |
| `config/systemd/user/llama-router.service` | A | hosts/aurora | llama-server for @aurora on the 7900 XT (`-ngl 999`). The `inference` server for nimbus is a separate choice (phase 8). |
| `config/systemd/user/omarchy-bluetooth-reconnect.service` | A | hosts/aurora | Runs bin/omarchy-bluetooth-reconnect (aurora's Magic Trackpad). |
| `config/systemd/user/ssh-tpm-agent.socket` | A | base | A mask (a symlink to /dev/null), so smartsocket's gpg-agent socket is the only SSH agent. It goes with the YubiKey setup. |
| `config/tmux/session-order.example` | A | base | An example for the session pins of base tmux.conf. |
| `config/tmux/sessions-menu` | A | base | The `f` session menu of base tmux.conf; it names no fleet command. |
| `config/tmux/sessions-ordered` | A | base | Lists sessions in pinned order for the base `s` chords. |
| `config/tmux/tmux.conf` | M | base | Edited in place: see the edits table. Its fleet lines are in the `hamr` layer's `config/tmux/layers/hamr.conf` (Hamr#1233-11). |
| `config/uwsm/default` | A | base | Session PATH under uwsm, the pair of path.conf. It is inert once uwsm is gone, so it leaves with the uwsm line in hosts/aurora. |
| `default/agents/skills/omarchy/SKILL.md` | M | base | Edited in place: see the edits table. |
| `default/onsen/drift-ignore` | A | base | The list itself, read by the tool. Its lines are sorted in their own table, and the file splits into one per layer. |
| `default/onsen/packages` | A | base | The list itself. Its lines are sorted in their own table, and the file splits into one per layer. |
| `default/onsen/services` | A | base | The list itself. Its lines are sorted in their own table, and the file splits into one per layer. |
| `default/pacman/pacman-edge.conf` | M | base | Edited in place: see the edits table. |
| `docs/onsen-logo.svg` | A | base | The README's logo. |
| `etc/modprobe.d/bluetooth.conf` | A | hosts/aurora | Turns off btusb autosuspend for aurora's UB500 dongle. Elsewhere it would also keep any built-in Bluetooth awake, which costs battery on a laptop. |
| `etc/modules-load.d/onsen-ntsync.conf` | A | gaming | Loads ntsync for Proton; the plan names ntsync under `gaming`. |
| `etc/polkit-1/rules.d/99-pcscd-wheel.rules` | A | base | Lets scdaemon reach the YubiKey outside a logind session; part of the YubiKey setup. |
| `etc/skel/.gnupg/common.conf` | A | base | The YubiKey's gpg setup, which every workstation uses for signing and SSH. |
| `etc/skel/.gnupg/dirmngr.conf` | R | base | Moved from default/gpg; part of the YubiKey gpg setup. |
| `etc/skel/.gnupg/gpg-agent.conf` | A | base | The YubiKey's gpg setup, which every workstation uses for signing and SSH. |
| `etc/skel/.gnupg/scdaemon.conf` | A | base | The YubiKey's gpg setup, which every workstation uses for signing and SSH. |
| `etc/skel/.ssh/config` | A | base | The SSH client config: github, gitea and the operator's hosts through the YubiKey. Nimbus needs the same client. |
| `etc/ssh/sshd_config.d/50-onsen.conf` | A | ssh-in | The operator's rule (answer 1): SSH in is a feature. Nimbus kept sshd off at the cut and takes the feature since 2026-12-27. |
| `etc/sudoers.d/50-onsen-agent-sudo` | A | sudo | Passwordless sudo for wheel, so agents can run privileged steps unattended. In `hamr` at the cut, so that a laptop with no fleet kept sudo's password; its own feature since 2026-12-27, when the operator wanted it on nimbus too. |
| `etc/systemd/resolved.conf.d/50-onsen-dns.conf` | A | base | DNS over TLS with a fallback, which suits a laptop on any network. |
| `etc/systemd/system/ollama.service.d/cpu-embedder.conf` | A | hamr | The plan's "CPU embedder" under `hamr`: hamr-memory's embedder on the CPU. Its reason is ROCm's idle draw on aurora's GPU, and on a host with no GPU it changes nothing. |
| `etc/udev/rules.d/62-onsen-respeaker-xvf3800.rules` | A | hosts/aurora | Grants access to aurora's reSpeaker array. |
| `etc/udev/rules.d/70-onsen-bluetooth-link-policy.rules` | A | hosts/aurora | Runs the link-policy fix for aurora's Magic Trackpad. |
| `etc/udev/rules.d/71-onsen-jetkvm-pointer.rules` | A | hosts/aurora | Maps the JetKVM's absolute pointer, using aurora's monitor layout. |
| `logo.txt` | M | base | Edited in place: see the edits table. |
| `migrations/1781587663.sh` | M | base | A migration: see the migrations table. |
| `migrations/1788996284.sh` | M | base | A migration: see the migrations table. |
| `migrations/1791723398.sh` | M | base | A migration: see the migrations table. |
| `migrations/1791797200.sh` | A | base | A migration: see the migrations table. |
| `migrations/1791830300.sh` | A | ssh-in | A migration: see the migrations table. |
| `migrations/1791858700.sh` | A | hamr | A migration: see the migrations table. |
| `migrations/1791858701.sh` | A | sudo | A migration: see the migrations table. |
| `migrations/1791864400.sh` | A | gaming | A migration: see the migrations table. |
| `migrations/1791972923.sh` | A | base | A migration: see the migrations table. |
| `migrations/1791972924.sh` | A | apps | A migration: see the migrations table. |
| `migrations/1791972925.sh` | A | dictation | A migration: see the migrations table. |
| `migrations/1791972926.sh` | A | base | A migration: see the migrations table. |
| `migrations/1792042330.sh` | A | base | A migration: see the migrations table. |
| `migrations/1792891069.sh` | A | hosts/aurora | A migration: see the migrations table. |
| `migrations/1798034584.sh` | A | hosts/aurora | A migration: see the migrations table. |
| `shell/plugins/bar/Bar.qml` | M | base | Edited in place: see the edits table. |
| `shell/plugins/services/idle/IdleModel.js` | M | base | Edited in place: see the edits table. |
| `shell/plugins/services/idle/Service.qml` | M | base | Edited in place: see the edits table. |
| `test/shell.d/bluetooth-link-policy-test.sh` | A | hosts/aurora | Tests bin/omarchy-bluetooth-link-policy, and moves with the script it tests. |
| `test/shell.d/desktop-env-test.sh` | A | base | Tests bin/omarchy-desktop-env. |
| `test/shell.d/idle-test.sh` | M | base | Edited in place: see the edits table. |

## The 25 files edited in place

Carry: (1) the edit is for every workstation and stays in base; (2) a file of the layer's own, through a drop-in or a load point; (3) the layer replaces the base file whole, and the row names what upstream change that would hide.

| File | Layer of the edit | Carry | How |
|---|---|---|---|
| `README.md` | base | 1 | The edition's own description. It stays, and phase 7 rewrites it for two machines. |
| `bin/omarchy-launch-screensaver` | base | 1 | It starts Onsen Matrix only when `onsen-matrix` is installed, and otherwise falls through to upstream's launcher. On a host without local:onsen-matrix the block never runs, so it is inert where it is not wanted. Its `desc:LG Electronics` pin is aurora's, but moving it would need a whole-file replacement of an upstream script. Kept in base on purpose (question 3). |
| `bin/omarchy-reinstall-configs` | base | 1 | Leaves ~/.ssh and ~/.gnupg out of the skel replay, which every machine with a YubiKey wants. |
| `config/chromium-flags.conf` | hosts/aurora | 3 | It adds `/home/drekar/.local/share/proxy-routes/extension` (Hamr#842, the SOCKS route) to `--load-extension`. That directory is hand-installed on aurora, and elsewhere Chromium would report a missing extension. Chromium reads one flags file, with no drop-in, so the host replaces it whole. **Hidden:** upstream's changes to the flags, such as a new bundled extension in that same `--load-extension` line or a Wayland flag. Unless proxy-routes becomes part of a feature (question 5). |
| `config/foot/foot.ini` | base | 1 | Shift+Return as ESC CR, so a newline reaches Grok and other TUIs. It is a terminal binding with no hardware in it. |
| `config/git/config` | base | 1 | main as the default branch, YubiKey signing, the operator's identity, and gh as the HTTPS credential helper. Nimbus is his and signs with the same card. |
| `config/hypr/bindings.lua` | base | 1 | Vim focus and move keys, Super+Ctrl+N for monitor focus, the hold-Super beacon, and trackpad resize. Nothing in it is aurora's. |
| `config/hypr/hyprland.lua` | apps | 2 | Split (Hamr#1233-11). The two Thunderbird float rules are in the `apps` layer's `config/hypr/layers/apps.lua`. Base keeps one edit: after `require("hypr.autostart")` and before `default.hypr.toggles`, a line that loads every file in `~/.config/hypr/layers/` with upstream's own `require_all`. That is all the fork still changes in the file. |
| `config/hypr/input.lua` | base | 1 | Compose on Right Alt, the faster key repeat, the touchpad settings and three-finger swipes stay in base: the laptop wants all of them. The JetKVM's `hl.device` line is in hosts/aurora's `config/hypr/layers/aurora.lua`, through the load point above (2, Hamr#1233-11). |
| `config/hypr/looknfeel.lua` | base | 1 | No gaps, the lone-border function the beacon uses, the bottom-edge bar reveal and the green border. Nothing in it is aurora's. |
| `config/hypr/monitors.lua` | hosts/aurora | 3 | Every edit in it is aurora's: the TV row (DP-3, HDMI-A-1, DP-2 at 1.25), the JetKVM screen, `omarchy_monitor_panel_settings = false` and GDK_SCALE=2. So the file moves whole to hosts/aurora, and base goes back to upstream's (`quattro@upstream`); nimbus then gets the panel's own monitor handling. **Hidden:** upstream's later changes to the layout file, which onsen update shows after each fetch, as for every file a layer replaces. |
| `config/omarchy/defaults/dictation` | dictation | 3 | The whole file is one word, the backend (`voxtype` against upstream's `superwhisper`). Base goes back to upstream's, and `dictation` replaces it. **Hidden:** only upstream changing its default backend, which is the very choice the layer makes. Migration 1791972925's installer also writes it, so the replacement may prove redundant once it runs. |
| `config/omarchy/extensions/omarchy-menu.jsonc` | base | 1 | The Screensaver row runs `omarchy-launch-screensaver matrix`, which falls back to the stock launcher when onsen-matrix is missing. It is inert without local:onsen-matrix, like the launcher. Kept with it in base (question 3). |
| `config/omarchy/shell.json` | base | 1 | The bar at the bottom, opaque, as an overlay, plus the onsen.beacon plugin. This is the edition's desktop, wanted on the laptop too. |
| `config/tmux/tmux.conf` | base | 2 | Split (Hamr#1233-11). The vim chords, session menus, status line and TPM stay in base. The fleet's lines are in the `hamr` layer's `config/tmux/layers/hamr.conf`: `#(hamr-notify status)` in status-format[1], `@hugr_state` in the window pills, `bind a` (hamr-notify jump), and `hamr-status --save-order` on the swap binds. Base sets the same lines without the fleet's part, and `hamr.conf` replaces each. The load point, `source-file -q ~/.config/tmux/layers/*.conf`, comes after the binds, since base's would otherwise replace the layer's. The earlier `source-file -q ~/.config/tmux/onsen.conf` is the theme palette's. |
| `default/agents/skills/omarchy/SKILL.md` | base | 1 | One paragraph on omarchy-desktop-env, which is base. |
| `default/pacman/pacman-edge.conf` | base | 1 | Adds the `[onsen]` repository, which every host needs because each builds its own two packages. This file is the x86 template; phase 3 added the same lines to the two under `default/pacman/aarch64*/`. |
| `logo.txt` | base | 1 | The edition's logo. |
| `migrations/1781587663.sh` | base | 1 | The omarchy-nvim guard goes with base's removal of omarchy-nvim. |
| `migrations/1788996284.sh` | base | 1 | As above. |
| `migrations/1791723398.sh` | base | 1 | As above. |
| `shell/plugins/bar/Bar.qml` | base | 1 | The `bar.overlay` property that base shell.json sets. |
| `shell/plugins/services/idle/IdleModel.js` | base | 1 | Hamr#902: the end of an idle cycle does not wake the displays under the lock. It was found on aurora's OLEDs, but it is right on any screen. |
| `shell/plugins/services/idle/Service.qml` | base | 1 | Calls the guard above. |
| `test/shell.d/idle-test.sh` | base | 1 | Tests the idle guard. |

## Package lines (129)

"`<layer>`, packages.x86" means that layer's `packages.x86` file, for a package with no aarch64 build (the wiki's Onsen-Package-Audit).

| Line | Layer | Reason |
|---|---|---|
| `amd-ucode` | platforms/x86 | One of the audit's five boot-chain lines (the spec puts them in platforms/x86). Strictly it belongs to AMD CPUs: an Intel x86 host wants intel-ucode (question 4). |
| `omarchy-keyring` | base | Omarchy's signing keys, on every platform (`any`). |
| `efibootmgr` | platforms/x86 | The x86 installer's UEFI entry. A Mac's boot chain comes with its image. |
| `mkinitcpio` | platforms/x86 | The x86 installer's initramfs. A Mac's image brings its own boot chain (question 4). |
| `sudo` | base | Every machine needs it. |
| `-omarchy-nvim` | base | Base ships config/nvim in its place. |
| `neovim` | base | The editor behind config/nvim. |
| `-kdenlive` | base | Leftovers from the stock 4.0.4 ISO. A removal of a missing package does nothing, and any machine installed from that ISO has them. |
| `-xournalpp` | base | As above. |
| `-dua-cli` | base | As above. |
| `-tensaku` | base | The line's own reason: a fresh ISO install needs it, because the drift check runs before migrations. |
| `-noto-fonts-cjk-vf` | hosts/aurora | Kept out only because onsen-matrix loads the static CJK fonts by path. It goes with local:onsen-matrix. |
| `noto-fonts-cjk` | hosts/aurora | The static fonts onsen-matrix needs. It goes with local:onsen-matrix. |
| `atuin` | base | Shell history, in base in the plan. |
| `bash-preexec` | base | atuin's hook. |
| `pcsclite` | base | YubiKey. |
| `ccid` | base | YubiKey. |
| `yubikey-manager` | base | YubiKey. |
| `pam-u2f` | base | Touch-to-sudo with the YubiKey. |
| `jujutsu` | base | jj is base in the plan. |
| `git-delta` | base | Git's pager, set in base git/config. |
| `difftastic` | base | GIT_EXTERNAL_DIFF in base bash/rc. |
| `github-cli` | base | Base git/config uses `gh auth git-credential` for HTTPS to GitHub. |
| `gitea-cli` | hamr | tea: the fleet's path for Gitea pull requests (Hamr#361). |
| `aur:hunk-bin` | dev | The diff viewer for reviews. |
| `go` | base | The plan keeps Go in base (onsen itself, smartsocket). |
| `rustup` | dev | Rust, in the plan's `dev`. |
| `bun-bin` | dev | Bun. |
| `clang` | dev | clang. |
| `llvm` | dev | With clang. |
| `python-pip` | dev | A language tool. |
| `jdk21-openjdk` | dev | JDK. |
| `gradle` | dev | Gradle. |
| `kotlin` | dev | Kotlin. |
| `aur:android-sdk` | android | Android SDK. x86_64 only (audit). |
| `aur:android-sdk-cmdline-tools-latest` | android | As above. |
| `android-tools` | android | adb and fastboot. |
| `jadx` | android | The APK decompiler, in the Android section. |
| `tailscale` | base | Tailnet, in base in the plan. |
| `syncthing` | base | In base in the plan; each host chooses its own folders. |
| `mosh` | base | The mosh client, which nimbus uses to reach aurora. Only its inbound ports are `ssh-in`. |
| `bind` | base | dig: network diagnostics, base in the plan. |
| `ethtool` | base | Network diagnostics. |
| `iperf3` | base | Network diagnostics. |
| `mtr` | base | Network diagnostics. |
| `ndisc6` | base | Network diagnostics. |
| `nmap` | base | Network diagnostics. |
| `tcpdump` | base | Network diagnostics. |
| `traceroute` | base | Network diagnostics. |
| `httpie` | dev | An API client. |
| `websocat` | dev | An API client. |
| `yq` | dev | A data tool, beside kubectl. |
| `kubectl` | dev | Named in the plan's `dev`. |
| `terraform` | dev | Named in `dev`. |
| `tflint` | dev | With terraform. |
| `podman` | dev | Named in `dev`. |
| `lazydocker` | dev | With podman. |
| `aur:linode-cli` | dev | config/bash/tools wraps it. |
| `aur:nak-bin` | hamr | The nostr CLI: the fleet's messaging plane. |
| `bitwarden` | apps | Named in the plan's `apps`. |
| `bitwarden-cli` | dev | config/bash/tools reads its tokens through bw. |
| `veracrypt` | base, packages.x86 (in phase 2, `platforms/x86`: the base has no x86 list of its own) | Opens the operator's encrypted volumes on any desk, but it has no aarch64 build (audit). On a Mac, `cryptsetup --type tcrypt` opens the same volumes. |
| `protonmail-bridge-core` | hamr | Mail for hamr-mail. |
| `python-pytorch-opt-rocm` | hosts/aurora | hamr-detect on the 7900 XT. The ROCm build is this GPU's, and hamr-detect runs only on aurora. |
| `python-torchvision` | hosts/aurora | Goes with the ROCm PyTorch above. |
| `perl-image-exiftool` | hamr | The curator. |
| `ollama-rocm` | hosts/aurora | The backend of `inference` on aurora's AMD GPU. `inference` itself names the ollama service, and each host names its backend (`ollama-vulkan` on a Mac). |
| `sunshine` | gaming | Named in the plan's `gaming`. |
| `voxtype-bin` | dictation | Named in `dictation`. It has an aarch64 build (audit). |
| `wtype` | dictation | Named in `dictation`. |
| `steam` | gaming | Named in `gaming`. |
| `gamemode` | gaming | Named in `gaming`. |
| `lib32-gamemode` | gaming, packages.x86 | No 32-bit x86 on ARM (audit). |
| `mangohud` | gaming | Named in `gaming`. |
| `lib32-mangohud` | gaming, packages.x86 | No 32-bit x86 on ARM. |
| `gamescope` | gaming | Named in `gaming`. |
| `lib32-vulkan-radeon` | hosts/aurora | The 32-bit driver for aurora's AMD GPU. Another x86 host with an AMD card would declare it too. |
| `ghostty` | base | The edition's terminal. |
| `brave-bin` | apps | The default browser. |
| `signal-desktop` | apps | Named in `apps`. |
| `slack-desktop` | apps | Named in `apps`. |
| `claude-desktop` | apps | Named in `apps`. |
| `openai-codex` | hamr | A fleet harness (agent CLIs are `hamr` in the plan). |
| `grok-cli` | apps | Grok Build, a harness the operator wants on every workstation (his answer of 12-25). |
| `claude-code` | apps | Claude Code, which the operator wants on every workstation (his answer of 12-25). |
| `spotify` | apps, packages.x86 | No aarch64 client (audit); a Mac takes the web app. |
| `obs-studio` | apps | Named in `apps`. |
| `thunderbird` | apps | Named in `apps`. |
| `google-chrome` | apps | A browser. |
| `chromium` | apps | A browser. |
| `owe-lockfeed` | base | The lock-screen wallpaper that Omarchy's own migration installs beside owe, on every machine. |
| `python-curl_cffi` | hamr | For yt-transcript's caption downloads, a fleet tool. |
| `dust` | base | Small tools. |
| `duf` | base | Small tools. |
| `tree` | base | Small tools. |
| `strace` | base | Diagnostics. |
| `nvtop` | base, packages.x86 (in phase 2, `platforms/x86`: the base has no x86 list of its own) | A GPU monitor with no aarch64 build. It sees no Apple GPU anyway. |
| `usbutils` | base | Diagnostics. |
| `dmidecode` | base | Diagnostics. |
| `gptfdisk` | base | Disk tools. |
| `libinput-tools` | base | Input diagnostics, for the trackpad too. |
| `wev` | base | Wayland input diagnostics. |
| `pandoc-cli` | dev, packages.x86 | A document tool with no aarch64 build. On a Mac it would be AUR `pandoc-bin`. |
| `codespell` | dev | A lint. |
| `cups-pdf` | printing | Named in `printing`. |
| `ipp-usb` | printing | Named in `printing`. |
| `llama-cpp` | hosts/aurora | llama-router for @aurora (Hamr#1076-1), sized to the 7900 XT. |
| `bpftrace` | base | Kernel tracing (diagnostics). |
| `smartmontools` | base | Drive health, wanted on every machine. |
| `quota-tools` | base | Reads the /tmp tmpfs quota, which every Omarchy has. |
| `ggml-hip` | hosts/aurora | llama.cpp's ROCm backend for the 7900 XT. |
| `base` | base | The base system. |
| `linux-omarchy` | platforms/x86 | One of the audit's five boot-chain lines. |
| `linux-omarchy-headers` | platforms/x86 | Follows the kernel. |
| `linux-firmware` | platforms/x86 | The x86 firmware set. A Mac's firmware comes with its image (question 4). |
| `limine` | platforms/x86 | One of the five boot-chain lines. |
| `btrfs-progs` | base | The installer's filesystem on every platform. |
| `zram-generator` | base | Upstream's aarch64 list names it too. |
| `pipewire` | base | Audio. |
| `pipewire-alsa` | base | Audio. |
| `pipewire-jack` | base | Audio; upstream's aarch64 list names it. |
| `pipewire-pulse` | base | Audio. |
| `libpulse` | base | Audio. |
| `gst-plugin-pipewire` | base | Audio; upstream's aarch64 list names it. |
| `sddm` | hosts/aurora | A leftover until greetd is proven on aurora (the plan's host layer). |
| `uwsm` | hosts/aurora | A leftover, as above. |
| `udiskie` | hosts/aurora | A leftover, as above. |
| `local:onsen-matrix` | hosts/aurora | The screensaver, pinned to aurora's LG TVs (question 3). |
| `local:hugr` | hamr | The hugr web app, the fleet's console. |

## Services (8)

| Unit | Layer | Reason |
|---|---|---|
| `system pcscd.socket` | base | YubiKey. |
| `system tailscaled.service` | base | The tailnet; tailscale is base. |
| `user syncthing.service` | base | Syncthing is base. Which folders a host shares is its own (answer 3). |
| `user podman.socket` | dev | Goes with podman. |
| `user omarchy-tailscale-receive.service` | base | Taildrop into ~/Downloads, with tailscale. |
| `user omarchy-bluetooth-reconnect.service` | hosts/aurora | aurora's Magic Trackpad. |
| `user hamr.service` | hamr | The fleet. |
| `system ollama.service` | inference, services.x86 | The model server on 11434, in `inference`'s x86 list. The shared list stays empty until phase 8 chooses nimbus's engine. The reason on this line, the hamr-memory embedder, is the CPU-only drop-in, which is `hamr`'s. |

## Drift-ignore lines (32)

| Glob | Layer | Reason |
|---|---|---|
| `.config/chromium/Default/*` | apps | Chromium is in `apps`. |
| `.config/obsidian/*` | base | Obsidian comes from upstream's base list. |
| `.config/fcitx5/*` | base | Upstream's input method. |
| `.config/cliamp/cliamp.*` | base | cliamp is upstream's. |
| `.config/cliamp/history.toml*` | base | cliamp. |
| `.config/cliamp/bookmarks_migrated` | base | cliamp. |
| `.config/cliamp/welcome_played` | base | cliamp. |
| `.config/omarchy/hooks/post-update.d/setup-agent.hook` | base | Written by Omarchy's first run on every machine. |
| `.config/omarchy/hooks/post-update.d/setup-fingerprint.hook` | base | As above. |
| `.config/omarchy/hooks/theme-set.d/10-owe-sync` | base | Written by Omarchy's migration. |
| `.config/omarchy/extensions/menu.sh` | base | As above. |
| `.config/omarchy/themes/*` | base | Omarchy's theme system. |
| `.config/omarchy/backgrounds/*` | base | As above. |
| `.config/omarchy/plugins/*` | base | As above. |
| `.config/btop/themes/*` | base | As above. |
| `.config/tmux/session-order` | base | Pins for base tmux.conf. |
| `.config/tmux/plugins/*` | base | TPM, from base tmux.conf (migration 1791972926). |
| `.config/btop/btop.conf` | base | btop is upstream's. |
| `.config/jj/repos/*` | base | jj is base. |
| `.config/jj/workspaces/*` | base | jj. |
| `.config/omarchy/shell.json` | base | Base ships the seed. |
| `.config/omarchy/defaults/*.lock` | base | Omarchy's defaults tools. |
| `.config/systemd/user/*.wants/` | base | Every systemctl enable writes here. |
| `.config/systemd/user/gpg-agent.service` | base | smartsocket's masks. |
| `.config/systemd/user/gpg-agent.socket` | base | As above. |
| `.config/systemd/user/gpg-agent-ssh.socket` | base | As above. |
| `.config/systemd/user/sunshine.service` | gaming | Sunshine's alias link. |
| `.config/systemd/user/voxtype.service` | dictation | voxtype's setup writes it. |
| `.config/herdr/*.sock` | base | herdr's runtime files (Ctrl+K in base bindings). |
| `.config/herdr/herdr-server.log` | base | herdr. |
| `.config/herdr/.plugins.lock` | base | herdr. |
| `.config/herdr/release-notes.json` | base | herdr. |

## Migrations (15)

A migration keeps its file name when it moves, so aurora does not run it again. "Not composed" means nimbus, with `apps`, `inference` and `laptop`, does not get it.

| Migration | Kind | Layer | What it does | On a fresh ARM laptop without aurora's hardware |
|---|---|---|---|---|
| `1781587663` | edited | base | Upstream's: copies remote-clipboard files from omarchy-nvim. The fork exits when omarchy-nvim is absent, because base ships config/nvim instead. | omarchy-nvim is a base removal, so it exits at once. |
| `1788996284` | edited | base | Upstream's: repairs the remote-clipboard provider. The same guard. | Exits at once, as above. |
| `1791723398` | edited | base | Upstream's: brings in Neovim's transparency files. The same guard. | Exits at once, as above. |
| `1791797200` | added | base | Creates the bar-off toggle once, so the bar starts hidden. Base looknfeel.lua shows it at the bottom edge. | Creates one flag file under ~/.local/state; the bar starts hidden. |
| `1791830300` | added | ssh-in | Enables sshd and lets 22/tcp and mosh's 60000-61000/udp in on tailscale0 only. | Composed since 2026-12-27, when nimbus took `ssh-in`: it runs once and turns sshd on, tailnet only. |
| `1791858700` | added | hamr | Masks systemd-oomd, so memory pressure does not end the fleet's app.slice. | Not composed. If it ran, the laptop would lose oomd's protection for no fleet's sake. |
| `1791858701` | added | sudo | Removes the hand-made /etc/sudoers.d/ssh-nopasswd once 50-onsen-agent-sudo is in place. | Composed since 2026-12-27, when nimbus took `sudo`. It does nothing there: nimbus never had the hand-made file. |
| `1791864400` | added | gaming | Opens Sunshine's streaming ports on tailscale0. | Not composed (nimbus has no `gaming`). If it ran, it would open ports with nothing listening. |
| `1791972923` | added | base | Appends a line to an existing ~/.bashrc that sources ~/.config/bash/rc. | Appends the line once. |
| `1791972924` | added | apps | Runs omarchy-install-browser brave and makes Brave the default browser. | Installs brave-bin, which has an aarch64 build (audit), and sets it as the default. |
| `1791972925` | added | dictation | Installs wtype and voxtype-bin, then runs omarchy-install-dictation-voxtype (the model and the user unit). | Not composed while dictation is off. If it ran, it would install the aarch64 voxtype-bin and download the model. |
| `1791972926` | added | base | Clones TPM and the plugins that base tmux.conf names into ~/.config/tmux/plugins. | Clones three repositories from GitHub: network on first run, nothing else. |
| `1792042330` | added | base | Applies the edition's bar once: bottom edge, opaque, overlay. | Sets the same bar. |
| `1792891069` | added | hosts/aurora | Removes aurora's hand-made btusb files once the packaged modprobe file carries the option. Then reloads udev and runs the link-policy fix. | Not composed. If it ran, the grep would fail and remove nothing. It would still reload udev and, with Bluetooth on, run omarchy-bluetooth-link-policy under sudo, which finds no trackpad and exits. |
| `1798034584` | added | hosts/aurora | Removes the hand-made reSpeaker rule once the packaged one is in place. | Not composed. If it ran, the test would fail and it would do nothing. |
