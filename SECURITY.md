# Security

## Reporting a problem

Please report security problems privately, not in a public issue: use
**Report a vulnerability** on the repository's **Security** tab. Describe
what you found, how to reproduce it, and which version you tested
(`remotemanager --version`).

## Supported versions

Only the latest release gets fixes.

## How the app handles secrets

- **Passwords are never saved.** The RDP password goes to FreeRDP over
  standard input (`/args-from:stdin`), not on the command line, so other
  users cannot read it from the process list. VPN passwords go to OpenVPN
  over its management socket. SSH passwords and key passphrases are typed
  into ssh in the terminal.
- **Logs** of RDP sessions are saved with the password masked, mode 0600.
- **Profiles** (`~/.config/remotemanager/profiles.json`) and copied VPN
  configs are readable by your user only.

## What to keep in mind

- **VPN runs OpenVPN as root** (through pkexec, which asks for your
  password). An `.ovpn` file can run scripts, so only use configs from a
  source you trust. The management socket is in your private runtime
  folder and OpenVPN accepts only your user on it.
- **RDP accepts any server certificate** (`/cert:ignore`), like many RDP
  clients on a LAN. Use it on networks you trust or over the VPN.
- **The shared folder** (your home folder by default) is readable and
  writable from the remote Windows session. Set a narrower folder per
  profile ("Shared folder") for servers you don't fully trust.
