-- The apps feature's window rules. ~/.config/hypr/hyprland.lua loads this
-- file on a machine that switches the feature on.

-- Thunderbird's calendar popup shares the main window's class. It maps with
-- an empty title; the event name is set after, and a float rule only sees
-- the initial title. The editor maps as "Edit Item" and is retitled the
-- same way. The main window maps as "Mozilla Thunderbird" and stays tiled.
o.window({
  class = "^org\\.mozilla\\.Thunderbird$",
  initial_title = "^$|^Edit Item$|^Edit Recurrence$|^Invite Attendees$|^Please Specify the Timezone$",
}, { float = true, center = true, size = { 860, 980 } })

-- Calendar reminders map as "Calendar Reminders" and are retitled
-- "1 Reminder" once the list loads. The dialog's own size is 600 by 300.
o.window({
  class = "^org\\.mozilla\\.Thunderbird$",
  initial_title = "^Calendar Reminders$",
}, { float = true, center = true, size = { 600, 300 } })
