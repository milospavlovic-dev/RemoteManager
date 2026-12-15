#!/usr/bin/env bash
# Remote Manager installer (per user, no root needed except to install
# missing system packages). Copy the whole Installation/ folder to the target
# machine and run it from there.
#
#   ./install.sh                  check prerequisites, install
#   ./install.sh --vpn-from DIR   also copy VPN configs from DIR
#   ./install.sh --check          only report what is missing
#   ./install.sh --yes            install missing packages without asking
#
# Installs to:
#   ~/.local/bin/remotemanager
#   ~/.local/share/applications/local.remotemanager.desktop
#   ~/.local/share/icons/hicolor/scalable/apps/local.remotemanager.svg
#   ~/.config/remotemanager/vpn/      (VPN configs, mode 0700)
set -euo pipefail

SRC="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
BIN_SRC="$SRC/remotemanager-linux-amd64"
APP_ID="local.remotemanager"

BIN_DIR="$HOME/.local/bin"
APPS_DIR="${XDG_DATA_HOME:-$HOME/.local/share}/applications"
ICON_DIR="${XDG_DATA_HOME:-$HOME/.local/share}/icons/hicolor/scalable/apps"
VPN_DIR="${XDG_CONFIG_HOME:-$HOME/.config}/remotemanager/vpn"

CHECK_ONLY=0 ASSUME_YES=0 VPN_FROM=""
while [ $# -gt 0 ]; do
    case "$1" in
        --check) CHECK_ONLY=1 ;;
        --yes|-y) ASSUME_YES=1 ;;
        --vpn-from) VPN_FROM="${2:?--vpn-from needs a directory}"; shift ;;
        -h|--help) sed -n '2,15p' "$0" | sed 's/^# \{0,1\}//'; exit 0 ;;
        *) echo "Unknown option: $1 (see --help)" >&2; exit 2 ;;
    esac
    shift
done

if [ -t 1 ]; then B=$'\e[1m' R=$'\e[31m' G=$'\e[32m' Y=$'\e[33m' N=$'\e[0m'; else B="" R="" G="" Y="" N=""; fi
ok()   { echo "  ${G}✔${N} $*"; }
bad()  { echo "  ${R}✘${N} $*"; }
warn() { echo "  ${Y}!${N} $*"; }
die()  { echo "${R}Error:${N} $*" >&2; exit 1; }

[ "$(id -u)" -ne 0 ] || die "run this as your normal user, not root (sudo is used only for packages)."
[ "$(uname -m)" = "x86_64" ] || die "the pre-built binary is x86_64 only; this machine is $(uname -m).
       Build from source instead (see README.md)."

[ -x "$BIN_SRC" ] || die "remotemanager-linux-amd64 not found next to install.sh ($SRC).
       From the source tree, build it with: make installation"

# ---- package manager and package names --------------------------------------
. /etc/os-release 2>/dev/null || true
PM=""
for id in ${ID:-} ${ID_LIKE:-}; do
    case "$id" in
        debian|ubuntu) PM=apt; break ;;
        fedora|rhel|centos) PM=dnf; break ;;
        arch) PM=pacman; break ;;
    esac
done

# pkg <what>: package that provides it for $PM (empty if unknown)
pkg() {
    case "$PM:$1" in
        apt:gtk) echo libgtk-4-1 ;;      dnf:gtk|pacman:gtk) echo gtk4 ;;
        apt:rdp) echo freerdp3-x11 ;;    dnf:rdp|pacman:rdp) echo freerdp ;;
        apt:ssh) echo openssh-client ;;  dnf:ssh) echo openssh-clients ;; pacman:ssh) echo openssh ;;
        *:vpn)   [ -n "$PM" ] && echo openvpn ;;
        apt:pkexec) echo pkexec ;;      dnf:pkexec|pacman:pkexec) echo polkit ;;
        *:term)  [ -n "$PM" ] && echo xterm ;;
    esac
}

install_cmd() {
    case "$PM" in
        apt) echo "sudo apt update && sudo apt install -y $*" ;;
        dnf) echo "sudo dnf install -y $*" ;;
        pacman) echo "sudo pacman -S --needed --noconfirm $*" ;;
    esac
}

have() { command -v "$1" >/dev/null 2>&1; }

# ---- checks ------------------------------------------------------------------
# Each check prints one line; missing ones are collected in MISSING (labels)
# and PKGS (packages to install). Everything checked here is required: the
# program is not installed while any of it is missing.
MISSING=() PKGS=() GTK_TOO_OLD=0

need() { # need <key> <label> → records a missing prerequisite
    bad "$2"
    MISSING+=("$2")
    local p; p="$(pkg "$1")"
    [ -n "$p" ] && PKGS+=("$p")
    return 0
}

check_all() {
    MISSING=() PKGS=() GTK_TOO_OLD=0
    echo "${B}Checking prerequisites${N}"

    # LD_BIND_NOW resolves every library symbol at load, so this catches both
    # a missing GTK 4 and one too old for this build. --version exits before
    # opening a window.
    local out
    if out="$(LD_BIND_NOW=1 "$BIN_SRC" --version 2>&1)"; then
        ok "GTK 4 ($out)"
    elif grep -q "cannot open shared object" <<<"$out"; then
        # e.g. "...: error while loading shared libraries: libgtk-4.so.1: cannot open..."
        local lib; lib="$(sed -n 's/.*shared libraries: \([^:]*\):.*/\1/p' <<<"$out" | head -1)"
        need gtk "GTK 4 runtime${lib:+ (missing $lib)}"
    else
        bad "GTK 4 is installed but too old for this build"
        echo "      ${out%%$'\n'*}"
        MISSING+=("newer GTK 4") GTK_TOO_OLD=1
    fi

    if have xfreerdp3 || have wlfreerdp3 || have sdl-freerdp3; then
        ok "FreeRDP 3 client"
    else
        need rdp "FreeRDP 3 client (xfreerdp3) — for RDP"
    fi
    if have ssh; then ok "OpenSSH client"; else need ssh "OpenSSH client — for SSH"; fi
    if have openvpn || [ -x /usr/sbin/openvpn ] || [ -x /sbin/openvpn ]; then
        ok "OpenVPN"
    else
        need vpn "OpenVPN — for VPN"
    fi
    if have pkexec; then ok "pkexec"; else need pkexec "pkexec — for VPN (asks for your password, runs OpenVPN as root)"; fi

    local t found=""
    for t in xdg-terminal-exec "${TERMINAL:-}" x-terminal-emulator kgx ptyxis gnome-terminal konsole xfce4-terminal xterm; do
        if [ -n "$t" ] && have "$t"; then found="$t"; break; fi
    done
    if [ -n "$found" ]; then ok "terminal ($found)"; else need term "terminal emulator — for SSH"; fi
}

check_all

if [ ${#MISSING[@]} -gt 0 ]; then
    echo
    if [ "$GTK_TOO_OLD" -eq 1 ]; then
        echo "${R}This build needs a newer GTK 4 than this system has${N} (built on Debian 13;"
        echo "Ubuntu 25.04 or newer also works). Build from source on this machine instead."
        exit 1
    fi
    if [ ${#PKGS[@]} -eq 0 ]; then
        echo "Install the missing items above with your distribution's package manager,"
        echo "then run ./install.sh again."
        [ "$CHECK_ONLY" -eq 1 ] && exit 1
        die "unsupported distribution (${PRETTY_NAME:-unknown}); cannot install packages automatically."
    fi
    cmd="$(install_cmd "${PKGS[@]}")"
    echo "Missing packages can be installed with:"
    echo "    ${B}$cmd${N}"
    [ "$CHECK_ONLY" -eq 1 ] && exit 1
    if [ "$ASSUME_YES" -eq 0 ]; then
        [ -t 0 ] || die "not interactive; run the command above or use --yes."
        read -r -p "Run it now? [Y/n] " ans
        case "${ans:-y}" in [Yy]*) ;; *) die "not installed. Run the command above, then ./install.sh again." ;; esac
    fi
    bash -c "$cmd" || die "package installation failed."
    echo
    check_all
    if [ ${#MISSING[@]} -gt 0 ]; then
        # e.g. a package name differs on this distro
        echo
        echo "Still missing:"
        printf '  - %s\n' "${MISSING[@]}"
        die "not installed. Install the items above with your package manager, then run ./install.sh again."
    fi
fi
[ "$CHECK_ONLY" -eq 1 ] && { echo; echo "${G}All prerequisites are present.${N}"; exit 0; }

# ---- install -----------------------------------------------------------------
echo
echo "${B}Installing${N}"
mkdir -p "$BIN_DIR" "$APPS_DIR" "$ICON_DIR"
install -m 0755 "$BIN_SRC" "$BIN_DIR/remotemanager"
ok "$BIN_DIR/remotemanager"
install -m 0644 "$SRC/$APP_ID.svg" "$ICON_DIR/$APP_ID.svg"
ok "$ICON_DIR/$APP_ID.svg"
# Exec gets the absolute path, so the menu entry works even if ~/.local/bin
# is not on PATH.
sed "s|@BIN@|$BIN_DIR/remotemanager|" "$SRC/$APP_ID.desktop" > "$APPS_DIR/$APP_ID.desktop"
chmod 0644 "$APPS_DIR/$APP_ID.desktop"
ok "$APPS_DIR/$APP_ID.desktop"
have update-desktop-database && update-desktop-database -q "$APPS_DIR" 2>/dev/null || true
# Refresh an existing user icon cache so it does not hide the new icon; don't
# create one (GTK scans the directory fine without it).
theme="${ICON_DIR%/scalable/apps}"
[ -f "$theme/icon-theme.cache" ] && have gtk-update-icon-cache && gtk-update-icon-cache -q -t "$theme" 2>/dev/null || true

mkdir -p "$VPN_DIR"
chmod 0700 "$VPN_DIR"
ok "$VPN_DIR (VPN configs go here)"

if [ -n "$VPN_FROM" ]; then
    [ -d "$VPN_FROM" ] || die "--vpn-from: $VPN_FROM is not a directory."
    n=0
    shopt -s nullglob nocaseglob
    for f in "$VPN_FROM"/*.ovpn "$VPN_FROM"/*.p12 "$VPN_FROM"/*.key "$VPN_FROM"/*.crt "$VPN_FROM"/*.pem; do
        if [ -e "$VPN_DIR/$(basename "$f")" ]; then
            warn "kept existing $(basename "$f")"
        else
            install -m 0600 "$f" "$VPN_DIR/"   # copies are private; originals untouched
            n=$((n + 1))
        fi
    done
    shopt -u nullglob nocaseglob
    ok "copied $n VPN file(s) from $VPN_FROM"
fi

echo
echo "${G}Done.${N} Start ${B}Remote Manager${N} from the applications menu, or run: remotemanager"
case ":$PATH:" in
    *":$BIN_DIR:"*) ;;
    *) warn "$BIN_DIR is not on your PATH; the menu entry works, the 'remotemanager' command needs a re-login or PATH change." ;;
esac
ls "$VPN_DIR"/*.ovpn >/dev/null 2>&1 || warn "no VPN configs yet: copy your .ovpn files (and keys) to $VPN_DIR"
