#!/usr/bin/env bash
# Removes Remote Manager installed by install.sh. Profiles and VPN configs in
# ~/.config/remotemanager are kept.
set -euo pipefail
APP_ID="local.remotemanager"
DATA="${XDG_DATA_HOME:-$HOME/.local/share}"
for f in "$HOME/.local/bin/remotemanager" \
         "$DATA/applications/$APP_ID.desktop" \
         "$DATA/icons/hicolor/scalable/apps/$APP_ID.svg"; do
    [ -e "$f" ] && rm -f "$f" && echo "removed $f"
done
command -v update-desktop-database >/dev/null && update-desktop-database -q "$DATA/applications" 2>/dev/null || true
echo "Kept ${XDG_CONFIG_HOME:-$HOME/.config}/remotemanager (profiles and VPN configs). Delete it by hand if you no longer need it."
