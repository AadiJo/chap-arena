# Repository Guidelines

## Project Structure & Module Organization
`main.go` is the entry point for the Go web server. `field/` owns the station assignment and drives the network
hardware through `network/` (access point, switch, SCC switches). `field/driver_station.go` is the optional FMS
connection to driver stations (off at startup) for enabling and disabling every robot. `field/telemetry.go` connects to
each robot's NetworkTables through the NT4 client in `nt/` and records each team's topics and sections to WPILOG or CSV for AdvantageScope (`field/recording*.go`). `model/` reads and writes the BoltDB `event.db`, which
is shared with full Cheesy Arena. `web/` serves the JSON API and the single-page UI in `web/static/`, embedded in the
binary: markup and CSS in `index.html`, logic in `app.js` (its header comment lists the markup contract), `topics.js`,
the rules for what a team records (shared with `demo.js` and mirrored in `field/telemetry.go`), `topic-tree.js` and
`topic-tree.css`, the topic tree both pages show, `helpers.js`, small helpers the page scripts share, and `demo.js`,
which fakes the API when the URL has `?demo`. `web/team.go` is the team page for driver stations (`web/team/`), on
its own port so the switch can open it to team networks without exposing the admin UI; it works out the station from
the request's address, serves recordings through `web/recordings.go`, and passes `/cam/` on to the overhead camera's
server (Chap Cam, a separate program at the address in settings) through `web/camera.go`. The admin UI passes `/cam/`
on the same way, and its header has a chip for the camera, from `field/camera.go` asking the camera whether it's there. `update/` checks GitHub for a newer release,
swaps it in for the running executable and restarts into it; `main.version` is set by `release.yml`. `setup/` is the
Windows setup wizard shipped in the Windows release, and `radio-api/` the patch to the access point's radio API it
installs; `release.yml` builds and tests the patched radio API.
`web/e2e_test.go` runs the whole app against a fake access point, `web/ethernet_e2e_test.go` against a fake switch and
SCCs, `web/driver_station_e2e_test.go` against fake driver stations, `web/telemetry_e2e_test.go` against fake NT4
robots, `web/team_e2e_test.go` covers the team page from each station's network, `web/recordings_e2e_test.go` its
downloads, `web/camera_e2e_test.go` its camera page against a fake Chap Cam, and `main_e2e_test.go` builds two versions of the app and has one update itself into the other through a fake
GitHub; all write transcripts to `e2e-output/`.

## Build, Test, and Development Commands
See `go.mod` for what version of Go to use.
1. `go build`
   Builds the `cheesy-arena` binary in the repo root.
1. `./cheesy-arena`
   Runs the server; open `http://localhost:8080` in a browser. Use `-db` and `-port` to run a scratch copy.
1. `go test ./...`
   Runs all Go tests across packages. Should be run after making any code changes to ensure nothing is broken.
1. `go fmt ./...`
   Formats all Go code in the repo. Should be run after making any code changes to ensure consistent style.

## Coding Style & Naming Conventions
Follow standard Go style: tabs for indentation, exported names in `CamelCase`, unexported in `camelCase`. Format code with `gofmt` before submitting changes. If you update a set of enum-style constants, run `go generate ./...` to refresh the generated enum string helpers. Keep package names short and domain-focused (matching existing directories like `field`, `game`, `partner`).

Order imports alphabetically without any grouping or empty lines between them or special treatment of standard library vs third-party imports. Update any files that don't adhere to this standard if editing them for other reasons. Don't use goimports.

## Testing Guidelines
Tests are Go `*_test.go` files co-located with packages (for example `field/`, `game/`, `partner/`, `playoff/`). Use `go test ./...` for the full suite and `go test ./field -run TestName` to target specific areas. When adding new behavior, add or update tests in the same package and prefer table-driven tests for coverage.

## Commit & Pull Request Guidelines
Commit messages in this repo are short, imperative sentences (for example “Fix driver station TCP reads”) and often include an issue/PR number in parentheses (for example “... (#258)”). Keep to that style.

PRs should include:
1. A clear summary of the change.
1. Test notes (exact commands run, for example `go test ./...`).
1. UI screenshots when changing `web/static/`.

## Configuration & Ops Notes
Cheesy Arena is designed to run as a local web server and uses BoltDB for data. For field networking and hardware integrations, see the project README and relevant `field/` or `plc/` code before making behavioral changes.
