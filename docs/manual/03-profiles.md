# 3. Profiles: add, change, find, delete

## Add a profile

1. Click **Add New**.
2. Choose **RDP** or **SSH**.
3. Fill in the form and click **Connect**.

![The connection form](../screenshots/connect.png)

The profile is saved when you click **Connect**, and the connection
starts right away. **Cancel** closes the form without saving anything.

Fields in both forms:

- **Label**: the name in the list. Two profiles of the same protocol
  can't have the same name (upper and lower case count as the same).
- **Server / IP**: a host name or an address. IPv6 addresses work too.
- **Port**: 3389 for RDP and 22 for SSH are filled in for you.
- **User**: required for SSH. For RDP it may be empty if the server asks
  for it.

The RDP fields (**Domain**, **Password**, **Fullscreen on this monitor**,
**Shared folder**) are described in [RDP](04-rdp.md). The SSH field
**Key file** is in [SSH](05-ssh.md).

## Change a profile

Open the profile (double-click, Enter, or **Connect**), change what you
need, and click **Connect**. The change is saved and the connection
starts. There is no separate Save button: the form is both the editor and
the way to connect.

Renaming a profile changes it in place; it does not make a copy.

## Find a profile

Start typing while the main window is active: the search field fills in
and the list shows only the profiles whose protocol, name or server
contain the text. For example `rdp`, `office` or `192.168.1.`. Clear the
field to see the whole list again.

## Delete a profile

Select it with a single click, click **Delete** and confirm. Only the
profile is removed: running sessions, key files and shared folders are
not touched.
