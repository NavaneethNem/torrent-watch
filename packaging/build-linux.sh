#!/usr/bin/env bash
set -euo pipefail
umask 022

export LC_ALL=C TZ=UTC
unset TAR_OPTIONS GZIP ZSTD_CLEVEL ZSTD_NBTHREADS

if [[ $# != 2 || ! $1 =~ ^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$ || -z $2 ]]; then
    printf 'Usage: %s VERSION OUTPUT_DIR (example VERSION: 0.1.0)\n' "$0" >&2
    exit 2
fi

version=$1
output_dir=$2
epoch=${SOURCE_DATE_EPOCH-0}
if [[ ! $epoch =~ ^(0|[1-9][0-9]{0,9})$ ]] || (( epoch > 8589934591 )); then
    printf 'SOURCE_DATE_EPOCH must be an integer between 0 and 8589934591.\n' >&2
    exit 2
fi
export SOURCE_DATE_EPOCH=$epoch

go_bin=$(command -v "${GO:-go}") || {
    printf 'Go is required. Set GO to its executable path or add it to PATH.\n' >&2
    exit 1
}
go_bin=$(realpath -- "$go_bin")
repo=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)
mkdir -p -- "$output_dir"
output_dir=$(cd -- "$output_dir" && pwd)
work=$(mktemp -d "$output_dir/.torrent-watch-build.XXXXXXXX")
trap 'rm -rf -- "$work"' EXIT

name=torrent-watch
homepage=https://github.com/NavaneethNem/torrent-watch
maintainer='Torrent Watch Contributors <contributors@torrent-watch.invalid>'
description='Search torrents and stream video in mpv'
dependencies=(mpv ca-certificates xdg-utils xclip wl-clipboard)

cd -- "$repo"
module_mode=readonly
if [[ -f vendor/modules.txt ]]; then
    module_mode=vendor
fi

GOENV=off GOWORK=off GOTOOLCHAIN=local GOFLAGS= GOEXPERIMENT= \
    CGO_ENABLED=0 GOOS=linux GOARCH=amd64 GOAMD64=v1 \
    "$go_bin" build -mod="$module_mode" -trimpath -buildvcs=false -o "$work/$name" .

# Stage only release documents and the executable.
install_docs() {
    local destination=$1 license_file
    install -d -m 0755 "$destination"
    install -m 0644 README.md LICENSE "$destination/"
    if [[ -f THIRD_PARTY_NOTICES.md ]]; then
        install -m 0644 THIRD_PARTY_NOTICES.md "$destination/"
    fi
    if [[ -d licenses ]]; then
        # Copy regular license files with fixed modes. Ignore symlinks and special files.
        find licenses -type f -print0 |
            while IFS= read -r -d '' license_file; do
                install -D -m 0644 -- "$license_file" "$destination/$license_file"
            done
    fi
}

archive() {
    local directory=$1
    shift
    tar --format=gnu --sort=name --mtime="@$epoch" --owner=root:0 --group=root:0 \
        -C "$directory" -cf - "$@"
}

portable="$name-$version-linux-amd64"
install_docs "$work/$portable"
install -m 0755 "$work/$name" "$work/$portable/$name"
archive "$work" "$portable" | gzip -n -9 > "$work/$portable.tar.gz"

package_data="$work/package"
package_docs="usr/share/doc/$name"
install -D -m 0755 "$work/$name" "$package_data/usr/bin/$name"
install_docs "$package_data/$package_docs"

# A Debian binary package is an ar archive with these three members in order.
debian="${name}_${version}_amd64.deb"
mkdir -- "$work/control"
{
    printf 'Package: %s\nVersion: %s\nArchitecture: amd64\n' "$name" "$version"
    printf 'Maintainer: %s\nHomepage: %s\n' "$maintainer" "$homepage"
    printf 'Section: video\nPriority: optional\n'
    printf 'Depends: %s\n' "$(printf '%s, ' "${dependencies[@]}" | sed 's/, $//')"
    printf 'Description: %s\n' "$description"
} > "$work/control/control"
{
    printf 'Torrent Watch builds on GoTorrent by Ismael Padilla.\n'
    printf 'Source: %s\n\n' "$homepage"
    if [[ -f THIRD_PARTY_NOTICES.md ]]; then
        printf 'See THIRD_PARTY_NOTICES.md for third-party attributions.\n\n'
    fi
    cat LICENSE
} > "$package_data/$package_docs/copyright"
printf '2.0\n' > "$work/debian-binary"
archive "$work/control" . | gzip -n -9 > "$work/control.tar.gz"
archive "$package_data" . | gzip -n -9 > "$work/data.tar.gz"
ar rcD "$work/$debian" "$work/debian-binary" "$work/control.tar.gz" "$work/data.tar.gz"

# Emit pacman's metadata directly so build paths and host package lists stay out.
arch="$name-$version-1-x86_64.pkg.tar.zst"
rm -- "$package_data/$package_docs/copyright"
install -D -m 0644 LICENSE "$package_data/usr/share/licenses/$name/LICENSE"
(
    cd -- "$package_data"
    size=$(find usr -type f -printf '%s\n' | awk '{ total += $1 } END { printf "%.0f", total }')
    {
        printf 'pkgname = %s\npkgbase = %s\nxdata = pkgtype=pkg\n' "$name" "$name"
        printf 'pkgver = %s-1\npkgdesc = %s\nurl = %s\n' "$version" "$description" "$homepage"
        printf 'builddate = %s\npackager = %s\nsize = %s\n' "$epoch" "$maintainer" "$size"
        printf 'arch = x86_64\nlicense = AGPL-3.0-only\n'
        printf 'depend = %s\n' "${dependencies[@]}"
    } > .PKGINFO
    find . -exec touch -d "@$epoch" -- {} +
    find . -mindepth 1 ! -path './.MTREE' -print0 | sort -z |
        bsdtar -cf - --format=mtree --no-recursion --uid 0 --gid 0 \
            --options='!all,use-set,type,uid,gid,mode,time,size,sha256,link' \
            --null -T - | gzip -n -9 > .MTREE
)
archive "$package_data" .PKGINFO .MTREE usr | zstd -q -T1 -19 > "$work/$arch"

for artifact in "$debian" "$arch" "$portable.tar.gz"; do
    mv -fT -- "$work/$artifact" "$output_dir/$artifact"
    printf '%s\n' "$output_dir/$artifact"
done
