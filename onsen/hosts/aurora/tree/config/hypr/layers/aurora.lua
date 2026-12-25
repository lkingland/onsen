-- Aurora's own devices. ~/.config/hypr/hyprland.lua loads this file.

-- The JetKVM's keyboard, driven from a Mac: macOS keeps Command for itself,
-- so Super never arrives. Its left Alt (the Mac's Option, which passes
-- through) is Super on this keyboard alone; the desk keyboards are untouched.
hl.device({ name = "jetkvm-usb-emulation-device", kb_options = "altwin:swap_lalt_lwin" })
