-- The laptop feature. ~/.config/hypr/hyprland.lua loads this file on a
-- machine that switches the feature on.

-- Each laptop's built-in keyboard, by the name `hyprctl devices` gives it. A
-- name matches no keyboard on the other laptops, so one list serves them all.
local built_in = {
  "apple-mtp-keyboard", -- nimbus, a MacBook Air
}

-- Caps Lock and Control swapped on that keyboard alone; one plugged in keeps
-- its own. A device's kb_options stand in place of input's, so they start
-- from what input.lua set (compose, the layout switch) and add the swap.
local options = hl.get_config("input.kb_options") or ""
for _, name in ipairs(built_in) do
  hl.device({ name = name, kb_options = (options .. ",ctrl:swapcaps"):gsub("^,", "") })
end
