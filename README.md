# Torrent Watch

Search torrents from a terminal, then click a result to stream it in mpv. A torrent with multiple videos opens a file picker. Playback can start as soon as the first pieces arrive, and seeking requests the pieces at the new position.

## Install on Linux

The release packages target **64-bit Intel and AMD desktops**. The Arch and Debian packages install mpv and the other runtime dependencies through your package manager. No Go installation is needed.

1. Open the [v0.1.0 release](https://github.com/NavaneethNem/torrent-watch/releases/tag/v0.1.0). Download the package for your distribution and `SHA256SUMS` into the same folder.
2. Open a terminal in that folder. Verify the download.

   ```sh
   sha256sum --ignore-missing -c SHA256SUMS
   ```

3. Install your package.

   **Arch Linux and Omarchy**

   ```sh
   sudo pacman -U ./torrent-watch-0.1.0-1-x86_64.pkg.tar.zst
   ```

   **Debian and Ubuntu**

   ```sh
   sudo apt update
   sudo apt install ./torrent-watch_0.1.0_amd64.deb
   ```

4. Start a search.

   ```sh
   torrent-watch sintel
   ```

### Other Linux distributions

1. Install `mpv`, CA certificates, `xdg-utils`, and `wl-clipboard` (Wayland) or `xclip` (X11) using your distribution's package manager. The clipboard and desktop utilities enable the copy and open shortcuts.
2. Download `torrent-watch-0.1.0-linux-amd64.tar.gz` and `SHA256SUMS` from the [release](https://github.com/NavaneethNem/torrent-watch/releases/tag/v0.1.0). Verify them as above, then extract and install.

   ```sh
   tar -xzf torrent-watch-0.1.0-linux-amd64.tar.gz
   mkdir -p ~/.local/bin
   install -m 755 torrent-watch-0.1.0-linux-amd64/torrent-watch ~/.local/bin/torrent-watch
   ~/.local/bin/torrent-watch sintel
   ```

## Use it

- **Click a result** or use the arrow keys and **Enter**. A single video opens immediately. For a season pack, click a row in the picker or highlight it and press **Enter**.
- **Close mpv** to return to the picker or search results. In the terminal, **Esc** cancels playback. **Esc** from an idle picker returns to results.
- **S** starts a new search. **?** shows shortcuts. **Q** quits from the results.

You can also open a magnet link or a local torrent file directly. The `play` command opens the main video file.

```sh
torrent-watch play 'magnet:?xt=urn:btih:…'
torrent-watch play ~/Downloads/video.torrent
```

The default search index is APIBay. Use `--index-url` to choose a compatible index. The index receives your search terms, and trackers and peers see your connection during playback. Torrent pieces are stored in a temporary folder and cleared when the playback session closes. Results without reachable peers may take time to start or be unavailable.

## Build from source

1. Install [Go 1.27 or later](https://go.dev/dl/) and the Linux runtime dependencies listed above.
2. Download and verify `torrent-watch-0.1.0-source.tar.gz` from the [release](https://github.com/NavaneethNem/torrent-watch/releases/tag/v0.1.0). The archive includes the Go dependency sources for Linux x86-64.
3. Extract, test, and build. These Go commands can run offline with the toolchain already installed.

   ```sh
   tar -xzf torrent-watch-0.1.0-source.tar.gz
   cd torrent-watch-0.1.0-source
   GOPROXY=off GOSUMDB=off CGO_ENABLED=0 go test -mod=vendor ./...
   mkdir -p ~/.local/bin
   GOPROXY=off GOSUMDB=off CGO_ENABLED=0 go build -mod=vendor -trimpath -buildvcs=false -o ~/.local/bin/torrent-watch .
   ~/.local/bin/torrent-watch sintel
   ```

A Git checkout can use `go mod download`, `go test ./...`, and `go build`. The Linux release packages are built with `packaging/build-linux.sh 0.1.0 dist`.

## License and credits

Torrent Watch is distributed under the [GNU Affero General Public License v3.0](LICENSE). It is a modified version of [GoTorrent](https://github.com/ismaelpadilla/gotorrent) by Ismael Padilla, based on revision `e1863c6`. The December 2026 changes add mpv streaming, file selection, improved terminal navigation, and Linux packaging. See [third-party notices](THIRD_PARTY_NOTICES.md) for dependency licenses and source locations.
