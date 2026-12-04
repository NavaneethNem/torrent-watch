# Linux release packages

Run the following from the source root with the Go version required by
`go.mod`, Bash, GNU coreutils, findutils, tar and ar, bsdtar, gzip, zstd,
awk and sed. On a fresh checkout, Go needs access to the modules listed in
`go.sum`. The vendored source release builds using its local `vendor/`.
Set `GO` to select a Go executable outside your PATH.

```sh
GO=/path/to/go packaging/build-linux.sh 0.1.0 /path/to/release-assets
```

The script builds one static Linux amd64 executable and stages it with README,
LICENSE and available attribution files from `THIRD_PARTY_NOTICES.md` and
`licenses/`. Finish those documents before building the release. The output
directory receives:

- `torrent-watch_0.1.0_amd64.deb`
- `torrent-watch-0.1.0-1-x86_64.pkg.tar.zst`
- `torrent-watch-0.1.0-linux-amd64.tar.gz`

Use `sudo apt install ./torrent-watch_0.1.0_amd64.deb` on Debian or
`sudo pacman -U ./torrent-watch-0.1.0-1-x86_64.pkg.tar.zst` on Arch Linux.
Both package managers use their configured repositories to resolve mpv,
ca-certificates, xdg-utils, xclip and wl-clipboard. For the standalone archive,
extract it and install those dependencies separately.

Use identical source and documentation, Go and archive-tool versions, and
`SOURCE_DATE_EPOCH` for byte-for-byte rebuilds. The epoch defaults to zero.
The script normalizes archive timestamps and ownership, uses deterministic
compression, and includes a generic packager identity. This script creates
unsigned binary packages. Arch metadata is generated directly for a portable
build process. The release checksum file is generated separately after the
binary packages and vendored source archive are complete.
