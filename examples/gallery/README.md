# Pele Mermaid Gallery

Run the native MyGo app from the repository root.

```sh
go run ./examples/gallery
```

Browse and edit an example for each of Pele's 33 built-in Mermaid diagram types. Choose a diagram in the sidebar, or use **Find sample** to search by type or example name. **Cmd+K** opens the picker on macOS and **Ctrl+K** opens it on other platforms. Use **↑**, **↓** and **Enter** to choose, or **Escape** to dismiss it. Focus returns to the control that opened the picker when it is still visible. When you jump from the source editor, you can keep typing in the selected sample's editor.

Source edits update the preview immediately. When Pele supplies a line and column, the preview shows both. **Reset** restores the example, and switching samples keeps each edited draft for the current session.

**Natural** uses each diagram's intrinsic layout. **Compact** gives the layout a narrower width. **Auto | Smooth | Ortho | Step | Linear** follows the active theme's default edge routing or overrides it for graph diagrams. **Fit** scales oversized drawings into the canvas. **100%** keeps the drawing at its layout size and lets you scroll it. Use **Pele | Agy** alongside **Dark mode** in the toolbar to switch between the four built-in appearances (`Pele Light`, `Pele Dark`, `Agy Light`, and `Agy Dark`). The app also supports **Cmd/Ctrl+=**, **Cmd/Ctrl+-** and **Cmd/Ctrl+0** for window content zoom.

## PNG snapshots

```sh
GALLERY_SNAPSHOT_DIR=/tmp/pele-gallery go run ./examples/gallery
```

The headless runner uses the same gallery and defaults to `GALLERY_THEME=pele`, writing 66 PNGs under `light/<type>.png` and `dark/<type>.png`. Set `GALLERY_THEME=agy` to export 66 PNGs under `agy-light/<type>.png` and `agy-dark/<type>.png`, or `GALLERY_THEME=all` to export all 132 PNGs across all four themes. Before writing files, it checks that MyGo can paint the Info diagram's version text.

On Ubuntu and Debian, install the text rendering libraries and fonts for the gallery and its tests.

```sh
sudo apt-get update
sudo apt-get install -y libpango-1.0-0 libpangocairo-1.0-0 fonts-noto-cjk
```

The `pele` command-line renderer and core packages run independently of these desktop text dependencies.

```sh
go test ./examples/gallery
```
