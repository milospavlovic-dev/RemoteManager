<img src="packaging/local.remotemanager.svg" width="96" alt="">

# RemoteManager

A small Linux desktop launcher for remote connections: RDP to Windows
machines, SSH to Linux servers and OpenVPN, from one list of saved
profiles. It is a GTK 4 front end for the tools that already do the work
well: FreeRDP 3, OpenSSH and OpenVPN. RemoteManager does not implement
RDP, SSH or VPN itself; all connections are made by these programs,
installed from your distribution.

| Dark theme | Light theme |
|---|---|
| ![The main window, dark](docs/screenshots/main-dark.png) | ![The main window, light](docs/screenshots/main.png) |

## Features

**RDP (FreeRDP 3)**
- Saved profiles: server, port, user, domain. The password is asked each
  time and never saved. It reaches FreeRDP through standard input, so it
  never shows in the process list.
- Window or fullscreen on the monitor the app is on.
- A shared folder in every session (your home folder by default, or one
  set per profile), clipboard and sound.
- A "Connecting…" window with Cancel until the remote screen is up. The
  list shows "● Connected" for each running session.
- Clear messages at the end: wrong password (Try Again), could not connect
  (Retry with the reason, e.g. "the server refused the connection"),
  session lost or ended (Reconnect).

**SSH**
- Opens in your own terminal emulator (the system's choice).
- Optional private key per profile, checked before connecting: it must
  exist, must not be the `.pub` half, and if other users can read it the
  app offers to fix the permissions (ssh refuses such keys).

**VPN (OpenVPN)**
- Connects without a terminal: the system asks for your password (pkexec)
  to run OpenVPN as root, then the app asks for the VPN username and
  password. The username is remembered per config, the password never.
- Status in the window: connecting, connected, reconnecting. A wrong
  password asks again; Disconnect is one button.
- Closing the app leaves the VPN up; the next start picks it up again.

![The connection form](docs/screenshots/connect-dark.png)

## Requirements

- x86_64 Linux with GTK 4.18 or newer (Debian 13, Ubuntu 25.04 or newer).
- FreeRDP 3 (`xfreerdp3`), OpenSSH client, OpenVPN, pkexec and a terminal
  emulator.

`install.sh` checks all of them and offers the command that installs what
is missing (apt; dnf and pacman package names are untested). Details in
[DEPENDENCIES.md](packaging/DEPENDENCIES.md).

## Install

Every [release](https://github.com/milospavlovic-dev/RemoteManager/releases/latest)
has a ready-made installer package, in three formats with the same
contents. Download one:

| File | How to use it |
|---|---|
| `RemoteManager-Installation-<version>.tar.gz` | unpack with `tar xzf` (any Linux) |
| `RemoteManager-Installation-<version>.zip` | unpack with `unzip` or the file manager |
| `RemoteManager-Installation-<version>.7z` | unpack with `7z x` |
| `SHA256SUMS` | check the download: `sha256sum -c SHA256SUMS --ignore-missing` |

Each package holds the `Installation/` folder with the program and
`install.sh`. Then:

```
cd Installation
./install.sh
```

It installs for your user only (`~/.local`), with a menu entry. To bring
existing VPN configs along (`.ovpn` plus their key files):
`./install.sh --vpn-from ~/path/to/VPN`. More in the
[installation README](packaging/README.md).

## Build from source

Needs Go 1.24 or newer, `libgtk-4-dev` and `libgirepository1.0-dev`.

```
git clone https://github.com/milospavlovic-dev/RemoteManager.git
cd RemoteManager
make check                          # vet + test + build
make installation VERSION=1.1.3     # Installation/RemoteManager-Installation-1.1.3.tar.gz
```

The first build takes 10-15 minutes (the GTK bindings); later builds come
from the cache.

## Documentation

The [user manual](docs/manual/README.md) covers installing and upgrading,
profiles, RDP, SSH, the VPN and troubleshooting.

## Where your data lives

- `~/.config/remotemanager/profiles.json`: saved connections, mode 0600.
  No passwords.
- `~/.config/remotemanager/vpn/`: VPN configs.
- `~/.cache/remotemanager/`: the last log of each RDP profile (password
  masked) and of the last VPN connection.

## Security

See [SECURITY.md](SECURITY.md).

## How it was built

RemoteManager started as a small bash tool with a YAD interface that I
made for my own use: one list of RDP and SSH connections plus the VPN,
without typing FreeRDP options by hand. That is where the idea comes
from. The bash version was my own hands-on work, with AI help on parts
of it.

In November 2026 I rebuilt it in Go with GTK 4, working with
**Claude Code** (Anthropic) as the developer. I decided what to build and
how it should behave, reviewed each change and accepted or sent back each
one, and tested every release on my own machines: RDP in a window and
full screen, SSH with keys, and OpenVPN. Claude Code wrote most of the
Go code.

Releases also went through code review: Claude Code's review and
**Qwen4**, running locally with llama.cpp, as a second reviewer. Each
finding was checked against the code before anything was changed.

## Contributing

Bug reports and ideas are welcome as issues. Code contributions are not
accepted for now, so the project keeps a single copyright holder and can
be offered under a commercial license as well (see below).

## License

Copyright (C) 2026 Milos Pavlovic

RemoteManager is free software, licensed under the
[GNU Affero General Public License v3.0 only](LICENSE) (AGPL-3.0-only).
You may use, study, change and share it. If you distribute a changed
version, or let others use it over a network, you must make your source
code available under the same license.

**Commercial license.** To build RemoteManager into a product without the
AGPL's obligations, a separate commercial license is available. Contact
me through my GitHub profile.
