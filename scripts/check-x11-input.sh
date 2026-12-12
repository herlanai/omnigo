#!/bin/sh
# Run once per fresh Xvfb server. The caller supplies a compiled
# omniwindow/nativewindow test binary and selects server or inline preedit.
set -eu
test "${OMNIGO_ISOLATED_X11:-}" = 1 || { echo "requires a disposable DISPLAY" >&2; exit 1; }
case "$2" in
    inline) enabled=True ;;
    server) enabled=False ;;
    *) exit 2 ;;
esac

# Keep the window manager and IM separate from the developer's settings.
workspace=$(mktemp -d)
export HOME="$workspace" XDG_RUNTIME_DIR="$workspace" XDG_CONFIG_HOME="$workspace/.config"
export XDG_DATA_HOME="$workspace/data" XDG_CACHE_HOME="$workspace/cache"
export LANG=C.UTF-8 LC_ALL=C.UTF-8 XMODIFIERS=@im=fcitx
export OMNIGO_TEST_X11_WM=1 OMNIGO_TEST_XIM_PINYIN="$2"
unset DBUS_SESSION_BUS_ADDRESS WAYLAND_DISPLAY
mkdir -p "$XDG_CONFIG_HOME/fcitx5/conf"
cat > "$XDG_CONFIG_HOME/fcitx5/profile" <<'PROFILE'
[Groups/0]
Name=Default
Default Layout=us
DefaultIM=pinyin

[Groups/0/Items/0]
Name=keyboard-us
Layout=

[Groups/0/Items/1]
Name=pinyin
Layout=

[GroupOrder]
0=Default
PROFILE
echo "UseOnTheSpot=$enabled" > "$XDG_CONFIG_HOME/fcitx5/conf/xim.conf"
echo '<JWM><Desktops width="1" height="1"/></JWM>' > "$HOME/.jwmrc"
jwm >"$workspace/jwm.log" 2>&1 &
wm=$!
fcitx5 --disable=wayland,dbus,classicui,clipboard,notifications,notificationitem,spell,ibusfrontend,dbusfrontend,kimpanel >"$workspace/fcitx.log" 2>&1 &
ime=$!
cleanup() {
    kill "$ime" "$wm" 2>/dev/null || true
    wait "$ime" || true
    wait "$wm" || true
    rm -rf -- "$workspace"
}
trap cleanup EXIT
# Wait for both X11 properties before opening a window. The caller also
# sets a process timeout to catch an unresponsive X server.
until xprop -root XIM_SERVERS | grep -q '@server=fcitx' &&
      xprop -root _NET_SUPPORTING_WM_CHECK | grep -q 'window id'; do
    if ! kill -0 "$wm" "$ime" 2>/dev/null; then
        cat "$workspace/jwm.log" "$workspace/fcitx.log" >&2
        exit 1
    fi
done
"$1" -test.v -test.timeout=30s -test.run '^Test(NativeX11(ManagedResize|Pinyin)|XIMPreedit)$'
