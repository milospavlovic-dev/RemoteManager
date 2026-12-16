# 2. Installing, upgrading and removing

## What you need

- An x86_64 (64-bit Intel/AMD) Linux with GTK 4.18 or newer: Debian 13,
  Ubuntu 25.04 or newer, or another distribution of the same age.
- FreeRDP 3, the OpenSSH client, OpenVPN, pkexec and a terminal emulator.
  You don't have to check these by hand: the installer does it.

## Install

1. Open the project's **Releases** page on GitHub and download
   `RemoteManager-Installation-<version>.tar.gz` (or the `.zip` or `.7z`
   with the same contents). Don't use the green **Code** button: that
   gives the source code, without the program.
2. Unpack it and run the installer:

   ```
   tar xzf RemoteManager-Installation-*.tar.gz
   cd Installation
   ./install.sh
   ```

3. Start **Remote Manager** from the applications menu.

The installer:

- checks all the tools at once and lists what is missing;
- shows the exact command that installs them (with `sudo`) and asks before
  running it. It installs nothing on the system without asking;
- installs the program for your user only, in `~/.local`, with an entry
  in the applications menu. No root is needed for this part;
- makes the folder for VPN configs, `~/.config/remotemanager/vpn/`.

Other options:

- `./install.sh --check` only reports what is missing, and changes
  nothing;
- `./install.sh --yes` installs missing packages without asking;
- `./install.sh --vpn-from ~/path/to/VPN` also copies your VPN configs:
  every `.ovpn`, `.p12`, `.key`, `.crt` and `.pem` from that folder. The
  copies are readable by you only; the originals are not touched, and a
  file that is already there is never overwritten.

Only the Debian and Ubuntu package names are tested. On Fedora or Arch,
install the tools with your package manager if the installer's command
fails, then run `./install.sh` again.

## Checking the download

Each release also has a `SHA256SUMS` file. In the folder with the
downloads:

```
sha256sum -c SHA256SUMS --ignore-missing
```

## Upgrade

Download the new release and run its `./install.sh`, the same as for a
new install. It replaces the program and keeps your profiles, VPN configs
and remembered VPN usernames.

## Remove

From the unpacked `Installation` folder:

```
./uninstall.sh
```

It removes the program and its menu entry and keeps
`~/.config/remotemanager` (profiles and VPN configs). Delete that folder
by hand if you no longer need it.

## Where your data lives

| What | Where |
|---|---|
| Profiles (no passwords) | `~/.config/remotemanager/profiles.json` |
| VPN configs | `~/.config/remotemanager/vpn/` |
| Last VPN username per config | `~/.config/remotemanager/vpn-users.json` |
| Last log of each RDP profile (password masked) | `~/.cache/remotemanager/last-rdp-<label>-<id>.log` |
| Output of the last VPN connection | `~/.cache/remotemanager/last-vpn.log` |

All of these are readable by your user only.

To move your profiles to another computer, install RemoteManager there
and copy `profiles.json` into the same place. SSH key files are saved as
paths, so copy the keys too, to the same paths.
