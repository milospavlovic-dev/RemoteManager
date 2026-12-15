# 6. VPN: OpenVPN

RemoteManager starts OpenVPN without a terminal and shows its status in
the main window. One VPN can be up at a time.

## Adding VPN configs

Put your `.ovpn` files, and the key and certificate files they refer to
(`.p12`, `.key`, `.crt`, `.pem`), in:

```
~/.config/remotemanager/vpn/
```

Or let the installer copy them: `./install.sh --vpn-from ~/path/to/VPN`
(see [Installing](02-install.md)).

The program lists the `.ovpn` files by their file names, e.g.
`office.ovpn`.

## Connecting

1. Click **VPN** (bottom right).
2. In **Select VPN**, pick a config and click **Connect** (or
   double-click it).
3. The system asks for **your own** password. This is pkexec: OpenVPN
   needs root to set up the network.
4. RemoteManager asks for the **VPN** username and password in
   **Sign in to VPN …**. The username is filled in from the last time;
   the password is never saved. A config whose certificate is protected
   by a password asks for that password instead.

A **Connecting VPN …** window shows the progress: *Contacting the
server…*, *Signing in…*, *Getting the configuration…*, *Setting up the
tunnel…*. **Cancel** stops it.

When the VPN is up, the status line shows `VPN is CONNECTED (name)` and
the button becomes **Disconnect VPN**.

## While connected

If the link drops, OpenVPN tries to restore it by itself and the status
line shows `RECONNECTING…`. You don't need to do anything.

Closing RemoteManager leaves the VPN up. The next time you start it, it
finds the running VPN and shows it again.

## Disconnecting

Click **Disconnect VPN** and confirm.

## When it doesn't work

- A wrong VPN password asks again: **Wrong username or password. Try
  again.**
- Closing the system password window (pkexec) cancels quietly.
- **VPN Failed** means OpenVPN stopped before the tunnel was up; **Retry**
  tries again.
- **VPN Disconnected** means a working VPN ended; **Reconnect** starts it
  again.

OpenVPN's own output of the last connection is in
`~/.cache/remotemanager/last-vpn.log`. Look there first when the reason
isn't clear.

## Good to know

OpenVPN runs as root, and an `.ovpn` file can tell it to run scripts.
Only use configs from a source you trust, such as your company's IT
department.
