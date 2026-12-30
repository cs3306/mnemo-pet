#!/usr/bin/env bash
# Builds dist/mnemo-pet_<version>_<arch>.deb  (needs go and dpkg-deb).
#   packaging/build-deb.sh [version] [arch]      arch: amd64 (default) | arm64
set -euo pipefail
here="$(cd "$(dirname "$0")/.." && pwd)"
version="${1:-}"; [ -n "$version" ] || version="$(git -C "$here" describe --tags --always --dirty 2>/dev/null | sed "s/^v//" || true)"; [ -n "$version" ] || version=0.0.0
case "$version" in [0-9]*.[0-9]*) ;; *) version="0.0~git${version//-/.}" ;; esac
arch="${2:-$(dpkg --print-architecture)}"
case "$arch" in amd64) goarch=amd64 ;; arm64) goarch=arm64 ;; *) echo "unsupported arch $arch" >&2; exit 2 ;; esac
UUID="mnemo-pet@cs3306"

root="$(mktemp -d)"; trap 'rm -rf "$root"' EXIT
install -d "$root/usr/bin" "$root/usr/lib/mnemo-pet" "$root/usr/share/mnemo-pet" \
  "$root/usr/share/gnome-shell/extensions/$UUID" "$root/usr/lib/systemd/user" \
  "$root/usr/share/doc/mnemo-pet" "$root/DEBIAN"

(cd "$here/petd" && CGO_ENABLED=0 GOOS=linux GOARCH="$goarch" \
  go build -trimpath -ldflags "-s -w -X main.version=$version" -o "$root/usr/bin/petd" ./cmd/petd)

cp -r "$here/plugins" "$root/usr/lib/mnemo-pet/plugins"
cp -r "$here/skins" "$root/usr/share/mnemo-pet/skins"
cp -r "$here/extension/." "$root/usr/share/gnome-shell/extensions/$UUID/"
ln -s /usr/share/mnemo-pet/skins "$root/usr/share/gnome-shell/extensions/$UUID/skins"
install -m 644 "$here/packaging/mnemo-pet.service" "$root/usr/lib/systemd/user/mnemo-pet.service"
install -m 644 "$here/LICENSE" "$root/usr/share/doc/mnemo-pet/copyright"
find "$root" -name __pycache__ -prune -exec rm -rf {} +
find "$root" -type d -exec chmod 755 {} + ; find "$root/usr/lib/mnemo-pet" "$root/usr/share" -type f -exec chmod 644 {} +
chmod 755 "$root/usr/bin/petd"

size="$(du -sk "$root/usr" | cut -f1)"
cat > "$root/DEBIAN/control" <<CTL
Package: mnemo-pet
Version: $version
Section: x11
Priority: optional
Architecture: $arch
Depends: python3, gnome-shell (>= 46)
Recommends: gnome-shell-extension-prefs, zenity
Installed-Size: $size
Maintainer: cs3306 <noreply@users.noreply.github.com>
Homepage: https://github.com/cs3306/mnemo-pet
Description: Desktop pet for GNOME Shell
 A desktop pet that lives on your GNOME desktop: animations, speech bubbles,
 reminders, skins that change with the time of day, and plugins. Everything
 runs on this machine; the daemon (petd) and the GNOME Shell extension talk
 over a private Unix socket.
CTL
install -m 755 "$here/packaging/postinst" "$root/DEBIAN/postinst"
install -m 755 "$here/packaging/prerm" "$root/DEBIAN/prerm"

mkdir -p "$here/dist"
out="$here/dist/mnemo-pet_${version}_${arch}.deb"
dpkg-deb --root-owner-group --build "$root" "$out" >/dev/null
echo "$out"
