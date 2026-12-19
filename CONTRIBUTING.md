# Contributing

## Setup

You need Go 1.27.3 or later. Everything else is Go: MyGo loads the system's
libraries with purego, so there is no cgo toolchain to set up, and the tests
render through MyGo's headless `ui.Tester`, without opening a window.

On Linux, MyGo draws text with Pango and Cairo, which it opens at run time.
Desktop distributions have them; on a minimal system or a container install
them and a font, for example `apt-get install libpangocairo-1.0-0
fonts-dejavu-core`. macOS and Windows need nothing extra.

## Checks

CI runs these on macOS, Linux and Windows; run them before you open a pull
request:

```sh
go vet ./...
go build ./...            # the library and every example
go test -race ./...
golangci-lint run ./...   # golangci-lint v2, also checks gofumpt formatting
go mod tidy -diff
```

| Path | Purpose |
| --- | --- |
| `*.go` | The package: the component catalog, the session and the native views. |
| `examples/*.oui` | Programs written for the official system prompt, shared by the tests and the examples. |
| `examples/chat` | The interactive chat demo, which also records the media in `media/` from `examples/chat-demo.json`. |
| `media/` | The demo's recordings and the logos, rendered from `examples/chat/mark.svg`. |
| `examples/renderer` | Renders one `.oui` file (`OPENUI_FILE=…`). |
| `examples/playground` | Edits the four programs beside their rendering; the docs site's playground, built for `js/wasm`. |
| `examples/spec`, `examples/prompt` | Print the LibrarySpec and the system prompt. |
| `docs/` | The docs site, built with [Blume](https://www.npmjs.com/package/blume) and pnpm. |
| `internal/docgen` | Writes the docs' component reference from the catalog. |

## Docs and playground

The site needs Node 22.19 or later and pnpm, which `docs/package.json` pins
(`corepack enable`, or any pnpm that follows `packageManager`):

```sh
cd docs
pnpm install
pnpm dev
```

`pnpm dev` and `pnpm build` first compile `examples/playground` to
WebAssembly with `docs/build-playground.sh`, which runs the MyGo CLI at the
version `go.mod` requires (`go run github.com/egoist/mygo/cmd/mygo@<version>
build -platform web`), so Go is the only other requirement. They then
regenerate `docs/content/components.md` with `go run ./internal/docgen`:
change a component's notes in `internal/docgen/main.go`, never in the page,
and commit the regenerated page; CI fails when it is out of date.

`pnpm build` writes the static site to `docs/dist/`. Deploy only that folder
(`vercel deploy --cwd docs/dist --prod`). The root `vercel.json` turns off
Vercel's Git deployments: their builders have no Go toolchain, so a Git build
would publish a site without its playground.

## How behaviour is decided

The language itself (parsing, streaming, state, actions, queries and
mutations) comes from [openui-go](https://github.com/Aniket-508/openui-go);
report language bugs there. This module decides only how components look and
behave in MyGo.

Every built-in component matches the official `@openuidev/react-ui` component
of the same name: the same positional parameters, in the same order, required
or optional the same way. So a model prompted for the official library writes
programs that render here unchanged. A test compares the catalog with the
official library golden in `testdata/official-library.json`, which is
exported from the published npm package and committed so the tests run
without Node.

## Updating the official library

The export script and its pinned `@openuidev/react-ui` live in
`internal/official/`. To move to a new release, change the version in its
`package.json`, then regenerate the golden from the repository root. The
script runs in a scratch directory so `node_modules` never lands in the
repository:

```sh
dir=$(mktemp -d)
cp internal/official/package.json internal/official/export.mjs "$dir"
(cd "$dir" && npm install --no-audit --no-fund --ignore-scripts && node export.mjs) > testdata/official-library.json
```

Commit the new golden together with the catalog changes that make the tests
pass again, and add a change file describing what users see change.

## Recording the media

The video, preview and screenshots in `media/` are recorded from the chat
demo: it plays the input script `examples/chat-demo.json` through MyGo's
headless tester, so the recording is the same however fast the machine is.
Each step happens at a time on the tester's clock: `tap` a widget by its key,
`type` text a character every so many seconds, press a `key`, `scroll` a
widget, or `wait`. Keys are the demo's own (`segment-orders`,
`segment-signup`, `segment-tickets`, `segment-showcase`, `composer`, `send`,
`stop`, `copy`, `transcript`) or a component's widget key from the session.
`TestDemoScript` plays the script without encoding it and fails when a step's
key shows nothing, so run the tests after changing the chrome or the widget
keys.

With [FFmpeg](https://ffmpeg.org/download.html) and its `libx264` encoder on
your `PATH`, regenerate all of the media, the logos included, from the
repository root:

```sh
go run ./examples/chat \
  -script examples/chat-demo.json -size 1200x800 -scale 1.5 \
  -fps 24 -duration 34.5 -pointer -video media/demo.mp4 -gif media/preview.gif \
  -snap media/orders.png=6 -snap media/signup.png=16.6 \
  -snap media/tickets.png=23.7 -snap media/showcase.png=34 -logo media
```

`-gif` keeps the first `-gif-seconds` (7.6) of the video, the Orders
sequence. `-from seconds` starts the video later in the script, which still
plays from the beginning, to record one part of a long script.
`-duration` is the exclusive end on the script clock, not the clip length:
`-from 10 -duration 15` records five seconds. Omit `-duration` to end one
second after the final step. A range must contain at least one video frame.
`-snap path=seconds` writes a PNG at that moment without the pointer; without
`-script`, `-snap path` writes the completed Orders reply alone. `-logo dir`
renders `logo-light.png` and `logo-dark.png` from `examples/chat/mark.svg`,
which the demo's header shows too. `-dark` records the chat panel dark.

They are drawn with the system's fonts, so a recording on another OS changes
every file: record on macOS, as the committed files were, to keep the diff to
what you changed.

## Changes and releases

If a change affects users of the package, add a change file and commit it
with your pull request:

```sh
knope document-change
```

Knope follows Cargo's rule before 1.0: `major` bumps 0.x.y to 0.(x+1).0, and
`minor` and `patch` both bump 0.x.y to 0.x.(y+1). So pick `major` for a
breaking change or a feature release and `patch` for a fix. Write the summary
for people using the package. Docs-only and tooling changes don't need one.

Releases are automated:

1. Each push to `main` runs **Prepare release**. While change files are
   pending, it opens or updates the `chore: prepare release` pull request,
   which bumps the version comment in `go.mod` and prepends `CHANGELOG.md`.
2. Merging that pull request runs **Release**, which tags `vX.Y.Z`, publishes
   the GitHub release and asks proxy.golang.org to fetch the version.
   pkg.go.dev lists it shortly after.

The Prepare release workflow works with the built-in `GITHUB_TOKEN`, but
GitHub doesn't run CI on pushes made with it. Add a `PAT` secret (a
fine-grained token with contents and pull-request write access to this repo)
to get checks on the release pull request.
