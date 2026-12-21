# Airborne visibility comparisons

These Linux developer fixtures start a live airborne flight. The [CSV inventory](scenarios.csv) gives each comparison a stable ID and a path relative to this directory. The regular game and binary packages do not provide this entry point.

## Prepare a private installation

Use a normal checkout, Go 1.27.3 with the project's module dependencies, Python 3.10+ and a POSIX shell. Interactive flight needs the normal desktop and audio libraries. Choose a writable test directory **outside the checkout**. Supply your own licensed original data and prepared assets. The layout is as follows.

- `package/` contains an extracted matching Linux package, including support.g2pak, plus `original/` and `assets/`. Follow the usual SETUP preparation procedure for this copy.
- `store/config.g2pak` is the SETUP configuration. The runner reads the current saved graphics, tuning and controls before every flight.
- `gs2000-visibility` is the developer build below. Rebuild when changing source. Keep all generated data private.

From the checkout root, set the path to your private installation and run the following.

```sh
export GOSHIP_VISIBILITY_INSTALL="$HOME/goship-test"
export GOSHIP2000_DATA_DIR="$GOSHIP_VISIBILITY_INSTALL/store"
(cd "$GOSHIP_VISIBILITY_INSTALL/package" && ./setup)
(cd src && CGO_ENABLED=0 go build -mod=readonly -trimpath -buildvcs=false -tags devtools -o "$GOSHIP_VISIBILITY_INSTALL/gs2000-visibility" ./game)
cd tests/scripts/visibility
./run-visibility.sh --list
./day/04-EURO-Poor.sh
./night/04-EURO-Poor.sh
./run-visibility.sh --theatre PHIL --time night --visibility Limited
```

All launchers also accept `--install /absolute/test/directory` instead of the environment variable. Listing only needs Python. Use Alt+O to preview and save changes **within the flight**. Alt+Q exits. To retain a change across comparisons, edit the shared test store in SETUP. To compare fading, choose enhanced terrain. Original terrain bypasses added attenuation.

## Repeatable capture

```sh
./run-visibility.sh --theatre EURO --time day --visibility Good --capture "$GOSHIP_VISIBILITY_INSTALL/good.png"
```

Choose unused .png and .json names in a writable directory. The headless path captures the initial internal frame and scenario metadata without waiting for user input. Compare frame hashes, supplied pose, aircraft, mission, world, seed and launch switches. Scratch paths vary. Standard output records the palette, visibility, resolved enum (1–4 in Excellent through Poor order, 0 for Original terrain), speed and tuning. Success returns 0, argument errors return 2, and other failures return a nonzero status.

The four worlds use fixed procedure seeds and supplied poses from `src/game/menus/visibility_flight.go`. In a disposable mission, the fixture sets the night (0x0200) and reduced (0x0100) flags before normal launch, using Realistic visibility. DAY applies to Excellent/Good and GREY to Limited/Poor. DARK takes priority at night. The same saved physical atmosphere and palette quantisation apply. The session forces Modern and the named description, disables the Legacy Copy Protection prompt in the disposable copy, suppresses enemy AI and leaves recording off. It omits career records and uses disposable saves. The temporary directory is removed on normal exit. No media, pilots or recordings belong in this tree.
