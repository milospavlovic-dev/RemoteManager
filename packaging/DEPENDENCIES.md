# Remote Manager — Dependencies

All items below are required. `install.sh` checks them all at once, lists
what is missing (for GTK also the exact missing library), offers one command
to install it all, and does not install the program while anything is still
missing. The app itself also warns on start if a tool was removed later.

## Required

| Tool | Used for | Debian / Ubuntu | Fedora | Arch | If missing |
|---|---|---|---|---|---|
| GTK 4 (4.18+) | the whole UI | `libgtk-4-1` | `gtk4` | `gtk4` | Program can't start. If GTK is present but too old, `install.sh` says so (build from source on that machine) |
| FreeRDP 3 (`xfreerdp3`, `wlfreerdp3` or `sdl-freerdp3`) | RDP | `freerdp3-x11` | `freerdp` | `freerdp` | RDP doesn't work |
| OpenSSH client (`ssh`) | SSH | `openssh-client` | `openssh-clients` | `openssh` | SSH doesn't work |
| OpenVPN | VPN | `openvpn` | `openvpn` | `openvpn` | VPN doesn't work |
| `pkexec` (polkit) | VPN (asks for your password and runs OpenVPN as root) | `pkexec` | `polkit` | `polkit` | VPN doesn't work |
| a terminal emulator | SSH sessions | any; `xterm` if none | any | any | SSH can't open a window |

The terminal is the system's choice: `xdg-terminal-exec`, then `$TERMINAL`,
then `x-terminal-emulator` (Debian/Ubuntu: `sudo update-alternatives --config
x-terminal-emulator`), then any of kgx, ptyxis, gnome-terminal, konsole,
xfce4-terminal, xterm.

Only the Debian package names are tested. Fedora and Arch names are
untested, and FreeRDP there may not install the binary as `xfreerdp3`.

## Build-time only

| Tool | Debian package |
|---|---|
| Go 1.24+ | `golang` |
| GTK 4 headers | `libgtk-4-dev` |
| GObject introspection (gotk4 build) | `libgirepository1.0-dev` |
