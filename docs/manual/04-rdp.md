# 4. RDP: Windows desktops

RDP sessions run in FreeRDP 3. RemoteManager prepares its options,
starts it, and tells you how the session ended.

## The RDP form

- **Domain**: `WORKGROUP` for a new profile. Change it to your Windows
  domain if the account is a domain account.
- **Password**: typed each time and never saved. It reaches FreeRDP
  through standard input, so it does not appear in the process list.
- **Fullscreen on this monitor**: opens the session full screen on the
  monitor where the RemoteManager window is. Without it, the session
  opens in a window that you can resize; the remote desktop follows the
  window's size.
- **Shared folder**: a folder of this computer that appears in the
  Windows session as a drive named `share` (in **This PC** in Explorer).
  Empty means your home folder. **Browse…** picks one. The path can't
  contain a comma.

Every session also gets the clipboard (copy and paste both ways) and
sound from the remote machine.

## Connecting

After **Connect**, a **Connecting to …** window shows until the remote
screen is up. **Cancel** or Escape stops the attempt. The profile's row
shows **◌ Connecting…**, then **● Connected**.

You can start several sessions at once, also to the same server. The
status line counts them.

## How a session ends

When FreeRDP stops, RemoteManager says why:

| Window | Means | Button |
|---|---|---|
| **Login Failed** | wrong user name, password or domain; also a locked account or an expired password | **Try Again** opens the form again |
| **Connection Failed** | the server could not be reached, e.g. "The server refused the connection. Check the address and port." or "The server did not answer. Check the address, and whether the VPN is connected." | **Retry** |
| **Connection Lost** | the session was up and the network dropped | **Reconnect** |
| **Session Ended** | the session closed: you signed out of Windows, someone else signed in to it, an administrator disconnected it, or it timed out | **Reconnect** |

The window says the reason when FreeRDP reports one, with FreeRDP's own
code below it for reference. When you close the FreeRDP window yourself,
you get one of these windows too; click **Close**.

## The session log

The end of each profile's last session is saved in
`~/.cache/remotemanager/last-rdp-<label>-<id>.log`, with the password masked.
It helps when a connection fails for a reason the message doesn't
explain.

## Good to know

- RemoteManager accepts the server's certificate without checking it
  (FreeRDP's `/cert:ignore`), as many RDP clients do on a local network.
  Use it on networks you trust, or over the VPN.
- The Windows session can read and write the shared folder. For servers
  you don't fully trust, set a narrower **Shared folder** than your home
  folder.
