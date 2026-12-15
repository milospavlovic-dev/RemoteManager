# 5. SSH: Linux servers

An SSH profile opens `ssh` in a new window of your terminal emulator. The
password or the key's passphrase is typed there, in ssh itself;
RemoteManager never sees it.

## The SSH form

- **User**: required.
- **Key file**: a private key for this server. Leave it empty to use your
  usual keys (`~/.ssh/id_*`) and ssh-agent. **Browse…** opens in
  `~/.ssh`. With a key file set, ssh offers only that key, so servers
  that allow few login attempts don't reject you for trying all your
  keys.

## Before connecting

If the profile has a key file, RemoteManager checks it first, because
ssh's own complaint would flash by in a terminal that closes at once:

- the file must exist;
- it must be the private key, not the `.pub` half;
- if other users can read it, ssh refuses it. RemoteManager shows
  **ssh refuses this key** and offers **Fix and Connect**, which makes
  the key readable by you only (`chmod 600`) and connects.

## The terminal

When ssh ends, the window waits with `Session closed. Press Enter to
exit.`, so you can read the last messages (for example why the server
closed the connection).

RemoteManager uses the terminal your system prefers, in this order:
`xdg-terminal-exec`, the `$TERMINAL` variable, `x-terminal-emulator`,
then the first it finds of kgx, ptyxis, gnome-terminal, konsole,
xfce4-terminal and xterm.

To choose another terminal on Debian or Ubuntu:

```
sudo update-alternatives --config x-terminal-emulator
```

## The first connection to a server

ssh asks whether you trust the server's key, as always. Answer in the
terminal. This is ssh's own check, and RemoteManager doesn't change it.
