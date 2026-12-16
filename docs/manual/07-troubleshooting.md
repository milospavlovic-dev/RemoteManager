# 7. Troubleshooting

Start with the logs:

- RDP: `~/.cache/remotemanager/last-rdp-<label>-<id>.log` (the last session of
  that profile);
- VPN: `~/.cache/remotemanager/last-vpn.log`;
- the program itself: start `remotemanager` in a terminal and repeat what
  went wrong; any messages appear there.

## Installing and starting

**`install.sh`: "remotemanager-linux-amd64 not found next to install.sh".**
You downloaded the source code (the green **Code** button) instead of the
release. Download `RemoteManager-Installation-<version>.tar.gz` from
**Releases**.

**`install.sh` says GTK is too old.**
The system has GTK older than 4.18 (e.g. Ubuntu 24.04, Debian 12). Use a
newer release of the distribution, or build from source on that machine
(see the main README).

**`remotemanager: command not found` in a terminal.**
`~/.local/bin` is not on your `PATH` yet. Log out and in again. The menu
entry works either way.

**"Remote Access Manager could not start".**
The window shows why. Most often `profiles.json` is damaged (for example
edited by hand). Move it away, start the program again with an empty
list, and fix the file or add the profiles again.

**System Check: "Some tools are missing".**
Install what it lists, e.g.
`sudo apt install freerdp3-x11 openssh-client openvpn pkexec`, or run
`./install.sh --check` from the installation folder.

## RDP

**Login Failed although the password is right.**
Check **User** and **Domain**. A local Windows account usually needs
`WORKGROUP` (or the computer's name) as the domain; a domain account
needs the domain.

**Connection Failed: "The server refused the connection".**
Wrong address or port, Remote Desktop is turned off on the Windows
machine, or a firewall blocks port 3389. If the machine is only reachable
over the VPN, connect the VPN first.

**RDP Error: "Shared folder not found".**
The profile's **Shared folder** was moved or deleted. Pick another one,
or empty the field to share your home folder.

**The `share` drive is missing in Windows.**
Look under **This PC** → **Redirected drives and folders**. Some servers
turn drive redirection off by policy.

**No sound or clipboard.**
The server may turn them off by policy. The session log shows what
FreeRDP agreed with the server.

## SSH

**SSH Error: "No supported terminal emulator found".**
No terminal emulator was found. Install one (e.g. `sudo apt install
xterm`) or choose one with `sudo update-alternatives --config
x-terminal-emulator`.

**"Permission denied (publickey)".**
The server doesn't accept the key. Check **Key file**, or empty it to try
your default keys and ssh-agent.

## VPN

**"No .ovpn config files found".**
Copy your `.ovpn` files to `~/.config/remotemanager/vpn/`.

**VPN Failed right after the password.**
Read `~/.cache/remotemanager/last-vpn.log`. Common causes: a key or
certificate file named in the `.ovpn` is missing from the folder, or the
VPN server can't be reached from this network.

**The VPN is up, but servers behind it don't answer.**
The VPN's routes or DNS may not cover them. This is set in the `.ovpn`
file and on the VPN server; ask whoever gave you the config.
