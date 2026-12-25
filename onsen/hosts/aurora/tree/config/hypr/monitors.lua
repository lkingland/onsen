-- Scale, resolution and arrangement are set from the monitor panel in the top
-- bar, as are refresh rate and rotation, and saved for each monitor in
-- ~/.local/state/omarchy/monitors/settings. This file is for what the panel
-- doesn't cover, and it loads after Omarchy's defaults. A choice made in the
-- panel still wins for that monitor, unless the panel's choices are switched
-- off below.
--
-- See https://wiki.hypr.land/Configuring/Basics/Monitors/
-- List current monitors and supported resolutions with: hyprctl monitors all

-- Onsen: this file alone sets every monitor. The desks are identical TVs
-- that the panel cannot tell apart, so the layout lives here, in the fork.
-- The panel's changes last only until Hyprland reloads.
omarchy_monitor_panel_settings = false

-- Monitor scale is Hyprland's scale for the output. It sizes everything
-- Wayland-native, accepts fractions (1.6, 1.75), and applies immediately.
-- "auto" lets Hyprland pick per display. These desks are LG 4K OLED TVs,
-- two 42" and a 48", and 1.25 is the step up from 1. At that scale each is
-- 3072 logical pixels wide, which is what the positions below count in.
local omarchy_monitor_scale = "1.25"
-- The TVs do 120 Hz over HDMI 2.1 but report 60 Hz as preferred, so the mode
-- is named.
local omarchy_monitor_mode = "3840x2160@120"
-- All three TVs report the same make, model and serial (0x01010101), so a
-- desc: match cannot tell them apart and the connector is the only stable
-- handle. DP-3 is the left desk, HDMI-A-1 the centre, DP-2 the right one
-- (the 48", added 2026-10-24). Positions are explicit so the row survives
-- any enumeration or hotplug order; auto-left only placed it right by luck.
-- The centre desk is on the GPU's own HDMI port (cables swapped 2026-11-18)
-- because only that port carries VRR: the DP-to-HDMI adapters (Synaptics
-- converters) report no VRR range to amdgpu. VRR 2 is fullscreen only, so
-- games get it and the desktop and video do not.
hl.monitor({ output = "DP-3", mode = omarchy_monitor_mode, position = "0x0", scale = omarchy_monitor_scale })
hl.monitor({ output = "HDMI-A-1", mode = omarchy_monitor_mode, position = "3072x0", scale = omarchy_monitor_scale, vrr = 2 })
hl.monitor({ output = "DP-2", mode = omarchy_monitor_mode, position = "6144x0", scale = omarchy_monitor_scale })
-- Any other output that appears lands to the left of the row.
hl.monitor({ output = "", mode = omarchy_monitor_mode, position = "auto-left", scale = omarchy_monitor_scale })
-- The JetKVM: its own 1080p screen at scale 1, placed to the left like any
-- later output. Matched by description, so it follows the KVM and not the
-- port.
hl.monitor({ output = "desc:JET POWER TECHNOLOGY CO. LTD. JetKVM v1 0xC0FFEE01", mode = "1920x1080@60", position = "auto-left", scale = 1 })

-- Keep a monitor off, such as the phantom output an Apple 6K XDR can show.
-- hl.monitor({ output = "DP-3", disabled = true })

-- Run a mode the panel doesn't offer: a resolution below 1080p or of another
-- shape, a fast rate at a resolution other than the current one, or a scale
-- outside its presets.
-- hl.monitor({ output = "DP-2", mode = "2560x1440@144", position = "auto", scale = 1.5 })

-- 10-bit color.
-- hl.monitor({ output = "DP-2", mode = "preferred", position = "auto", scale = 1, bitdepth = 10 })

-- Variable refresh rate (0 = off, 1 = always, 2 = fullscreen only, 3 = fullscreen games/video).
-- hl.config({ misc = { vrr = 2 } })

-- GDK scale is GDK_SCALE, the factor GTK draws its own UI at. It's what
-- sizes X11/XWayland windows, which Omarchy leaves unscaled so they stay
-- crisp instead of being stretched by the compositor. GTK only honors whole
-- numbers, so use the nearest integer to the monitor scale, and restart an
-- app for a change to reach it. With the panel's settings off, Omarchy
-- leaves GDK_SCALE to this file.
local omarchy_gdk_scale = 2
hl.env("GDK_SCALE", tostring(omarchy_gdk_scale))
