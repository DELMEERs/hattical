# hattical desktop

The Vue interface implements the seven desktop frames supplied in the Figma exports. Cytoscape renders the real graph, and the snapshot comparison shows the graph changes returned by the backend.

JetBrains Mono is bundled through Fontsource. For a local build with the design's AA Stetica typography, place the Regular and Medium OTF files in the Git-ignored `frontend/src/local-fonts/` folder as `aa-stetica-regular.otf` and `aa-stetica-medium.otf`. Builds without those files use an installed AA Stetica or the system fallback.

The production Wails binary embeds the Vite output. On Linux, install the development packages for GTK 3, WebKitGTK 4.1 and libsoup 3. Then build from the repository root:

```sh
npm --prefix frontend ci
npm --prefix frontend run build
go build -tags desktop,production,webkit2_41 -o bin/hattical-desktop ./cmd/hattical
```

To open the synthetic example without touching your usual database:

```sh
demo_dir=$(mktemp -d)
./bin/hattical-desktop --db "$demo_dir/demo.db"
```

Select **демо**. Choose a node or connection to inspect its evidence. The app reuses the same Go service and SQLite format as the CLI. The development server alone has no Wails bindings.
