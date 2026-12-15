# 1. Introduction and the main window

## What RemoteManager does

RemoteManager is a launcher. It does not draw remote screens or run
terminals itself. Instead it starts:

- **FreeRDP 3** for RDP: the Windows desktop opens in its own window or
  full screen;
- **ssh** in your terminal emulator for SSH;
- **OpenVPN** for the VPN, in the background, with the status shown in
  the main window.

Each saved connection is a **profile**: a name, a server, a port and a
user, plus a few options per protocol. Passwords are never saved: RDP
asks for one each time you connect, SSH asks in the terminal, and the VPN
asks in its own small window.

## The main window

![The main window](../screenshots/main.png)

From top to bottom:

- **The status line**: `Network Status: VPN is CONNECTED (name)`, or
  `DISCONNECTED`, and how many RDP sessions are connecting or connected.
  The program's version is on the right.
- **The search field**: type anywhere in the window to filter the list.
  The search matches the protocol, the name and the server.
- **The list of profiles**, e.g. `RDP: Office PC (192.168.1.20)`. A
  profile with a running RDP session shows **● Connected** (or
  **● Connected ×2** for two sessions); one that is starting shows
  **◌ Connecting…**.
- **The buttons**: **Connect**, **Add New**, **Delete**, and on the right
  **VPN** (**Disconnect VPN** while a VPN is up).

A single click selects a profile. A double-click or Enter opens it, the
same as **Connect**.

## When the program starts

It checks that FreeRDP 3, ssh, OpenVPN and pkexec are installed. If any is
missing, a **System Check** window lists what is missing and the command
that installs it. The rest of the program still works; only the protocol
whose tool is missing won't.

If a VPN started by RemoteManager is still running (for example after you
closed the program), the new window picks it up and shows it as
connected.

## Closing the program

Closing the window leaves SSH terminals and the VPN running. To end the
VPN later, start the program again and click **Disconnect VPN**.

End your RDP sessions before you close the program: it reports how a
session ended only while it is open.
