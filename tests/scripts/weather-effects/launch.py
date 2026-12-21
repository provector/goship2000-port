"""Play a generated mission from its briefing in a disposable developer store."""
import argparse
import json
import os
from pathlib import Path
import subprocess
import tempfile
import zipfile

HERE = Path(__file__).resolve().parent


def inventory():
    for path in sorted(HERE.glob("*/*.sh")):
        fields = path.stem.split("-")
        yield fields[0] + "-" + fields[-1], path.relative_to(HERE)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--list", action="store_true")
    parser.add_argument("case", nargs="?")
    parser.add_argument("--install", type=Path)
    parser.add_argument("--quiet-rain", action="store_true", help="mute only added ambience for comparison")
    parser.add_argument("--isolated",action="store_true")
    parser.add_argument("--store",type=Path)
    args = parser.parse_args()
    cases = dict(inventory())
    if args.list:
        for code, path in sorted(cases.items()):
            print(code, path)
        return 0
    if args.case not in cases:
        parser.error("Choose a case from --list")
    root = args.install or Path(os.environ.get("GOSHIP_WEATHER_INSTALL", HERE.parent))
    if not (root / "gs2000-visibility").is_file() and not args.install and "GOSHIP_WEATHER_INSTALL" not in os.environ:
        root = HERE.parents[3] / "working/stepW82/manual-test"
    root = root.resolve()
    native = root / "weather"
    if native.is_file():
        options = (["--quiet-rain"] if args.quiet_rain else []) + (["--isolated"] if args.isolated else [])
        if args.store:
            options.extend(["--store", str(args.store.resolve())])
        return subprocess.call([native,args.case,*options])
    if args.store:
        parser.error("--store needs the native weather launcher")
    print("Developer settings source: isolated legacy install", flush=True)
    binary, package = root / "gs2000-visibility", root / "package"
    if not binary.is_file() or not (package / "assets/core.g2pak").is_file():
        parser.error("Set GOSHIP_WEATHER_INSTALL to a prepared developer installation. See README.md")
    tmp = root / ".sessions"
    tmp.mkdir(mode=0o700, exist_ok=True)
    with tempfile.TemporaryDirectory(dir=tmp, prefix="briefing-") as name:
        session = Path(name)
        preset = json.loads((HERE / "recording.json").read_text())
        with zipfile.ZipFile(root / "store/config.g2pak") as src, zipfile.ZipFile(session / "config.g2pak", "w") as dst:
            for entry in src.namelist():
                if entry.startswith("careers/"):
                    continue
                data = src.read(entry)
                if entry == "settings.json":
                    settings = json.loads(data)
                    settings["runtime"].update(preset.pop("runtime"))
                    settings.update(preset, assets=str(package / "assets"), saves="saves",
                                    original=str(package / "original"), legacy_copy_protection=False)
                    data = json.dumps(settings).encode()
                dst.writestr(entry, data)
        env = dict(os.environ, GOSHIP2000_DATA_DIR=name, TMPDIR=name, XDG_CONFIG_HOME=name,
                   XDG_CACHE_HOME=str(root / "cache"), GOSHIP2000_DRY_AUDIO=str(int(args.quiet_rain)))
        for key in ("GOSHIP2000_TRIAL_PERSIST", "GOSHIP2000_TRIAL_WEATHER"):
            env.pop(key, None)
        print(cases[args.case], flush=True)
        return subprocess.call([binary, "dev", "-scenario", "weather-" + args.case,
                                "-app-dir", session, "-assets", package / "assets",
                                "-width", "1600", "-height", "1200"], cwd=package, env=env)


if __name__ == "__main__":
    raise SystemExit(main())
