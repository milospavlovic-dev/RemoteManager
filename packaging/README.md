# Installing Remote Manager on another machine

This folder is self-contained — copy the whole `Installation/` folder to the
target machine (USB stick, `scp`), or just `RemoteManager-Installation-<version>.tar.gz`
from this folder and unpack it there, then run:

```
./install.sh
```

To also bring your VPN configs along (`.ovpn` files plus their `.p12` /
`.key` / `.crt`):

```
./install.sh --vpn-from ~/path/to/VPN
```

Other options: `./install.sh --check` only reports what is missing;
`./install.sh --yes` installs missing packages without asking.

## What's in here

- `remotemanager-linux-amd64` — the pre-built program (x86_64 Linux).
- `install.sh` — checks prerequisites, offers to install missing packages
  (apt, dnf or pacman — it shows the exact command and asks first), then
  installs for the current user:
  - `~/.local/bin/remotemanager`
  - a **Remote Manager** entry with icon in the applications menu
  - `~/.config/remotemanager/vpn/` (mode 0700) for VPN configs; files copied
    with `--vpn-from` get mode 0600, originals are not touched, existing
    files are never overwritten
- `uninstall.sh` — removes the program and the menu entry; keeps
  `~/.config/remotemanager` (profiles and VPN configs).
- `local.remotemanager.desktop`, `local.remotemanager.svg` — menu entry and icon.

## SSH keys

An SSH profile can name a private key file ("Key file", with Browse… opening
in `~/.ssh`). Leave it empty to use your default keys / ssh-agent. Before
connecting, the app checks the key exists, isn't the `.pub` half, and offers
to `chmod 600` it if other users can read it (ssh refuses such keys). Key
passphrases are asked in the terminal and never saved.

## RDP sessions

After Connect a small "Connecting to …" window (with Cancel) stays up until
the remote screen is ready; the list then shows "● Connected" for that
profile. When a session ends you get a clear reason: wrong password (Try
Again), could not connect (Retry), or the session was lost / ended
(Reconnect). A folder is shared into every RDP session as "share": by
default your home folder, or the one set in the profile's "Shared folder"
field. The log of the last session is kept in
`~/.cache/remotemanager/last-rdp-<label>-<id>.log` (password masked) for troubleshooting.

## VPN

VPN (button at the bottom right) runs OpenVPN without a terminal: the
system asks for your password (pkexec, to run OpenVPN as root), then the app
asks for the VPN username and password. The username is remembered per VPN
config, the password never. While connecting a "Connecting VPN …" window
(with Cancel) shows the progress; after that the status line says
`VPN is CONNECTED (name)`, or `RECONNECTING…` while OpenVPN restores a
dropped link, and the button turns into **Disconnect VPN**. A wrong
password asks again; a failed or lost connection offers Retry / Reconnect.
Closing the app leaves the VPN up; the next start picks it up again. The
OpenVPN output of the last connection is in `~/.cache/remotemanager/last-vpn.log`.

## Where your data lives

- `~/.config/remotemanager/profiles.json` — saved connections (mode 0600).
  Passwords are never saved. Nothing about your connections is in this
  folder or in the program — a fresh install starts with an empty list.
- `~/.config/remotemanager/vpn/` — VPN configs.
- `~/.config/remotemanager/vpn-users.json` — last VPN username per config (no passwords).
- Your home folder is shared into RDP sessions by default (per profile: "Shared folder").
- `~/.cache/remotemanager/last-rdp-<label>-<id>.log` — log of each profile's last RDP session (mode 0600, password masked).
- `~/.cache/remotemanager/last-vpn.log` — OpenVPN output of the last VPN connection (mode 0600).

## Requirements

See `DEPENDENCIES.md`. In short: x86_64 Linux with GTK 4.18 or newer
(Debian 13, Ubuntu 25.04+), FreeRDP 3, OpenSSH client, OpenVPN, pkexec and a
terminal. `install.sh` checks all of them.

## Building from source

Needs Go 1.24+, `libgtk-4-dev` and `libgirepository1.0-dev`. From the project root:

```
make check          # vet + test + build
make installation   # build Installation/RemoteManager-Installation-<version>.tar.gz (from packaging/ + the binary)
make dev-install    # installation + install it on this machine
```

The first build takes several minutes (gotk4 bindings); later ones are cached.
