echo "Retire the hand-made reSpeaker XVF3800 udev rule the Onsen package now carries"

# etc/udev/rules.d/62-onsen-respeaker-xvf3800.rules (from omarchy-settings)
# grants the desktop user the array's USB node. A hand-made copy went in on
# aurora on 2026-12-23 under another name; remove it only once the packaged
# rule is in place, so the grant never lapses in between.
if [[ -f /etc/udev/rules.d/62-onsen-respeaker-xvf3800.rules ]]; then
  sudo rm -f /etc/udev/rules.d/62-respeaker-xvf3800.rules
  sudo udevadm control --reload 2>/dev/null || true
  sudo udevadm trigger --action=change --subsystem-match=usb --attr-match=idVendor=2886 2>/dev/null || true
fi
