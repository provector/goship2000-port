"""Start one private live visual comparison using the current SETUP preferences."""
import argparse
import csv
import json
import os
from pathlib import Path
import subprocess
import shutil
import sys
import tempfile
import zipfile

HERE = Path(__file__).resolve().parent

def launch(row, install, capture):
    world = row["world"]
    treatment = row["visibility"]
    lighting = row["time"]
    binary = install / "gs2000-visibility"
    if not os.access(binary, os.X_OK):
        raise ValueError(f"Build the devtools executable at {binary} (see README.md)")
    if capture and (capture.suffix != ".png" or capture.exists() or capture.with_suffix(".json").exists()):
        raise ValueError("Choose a new .png capture and unused companion .json path")
    package = install / "package"
    shared = install / "store"
    scratch = install / ".sessions"
    scratch.mkdir(mode=0o700, exist_ok=True)
    with tempfile.TemporaryDirectory(prefix="flight-", dir=scratch) as name:
        session = Path(name)
        with zipfile.ZipFile(shared / "config.g2pak") as saved, zipfile.ZipFile(session / "config.g2pak", "w") as test:
            # Settings and controller records share the configuration pack.
            # Career bindings point at the real pilot store and are unnecessary here.
            for record in saved.namelist():
                if record.startswith("careers/"):
                    continue
                content = saved.read(record)
                if record == "settings.json":
                    settings = json.loads(content)
                    settings.update(
                        original=str(package / "original"),
                        assets=str(package / "assets"),
                        saves="saves",
                        modern_visibility=True,
                        legacy_copy_protection=False,  # No interactive preflight in this copy.
                    )
                    settings.setdefault("atmosphere_debug", {})["force_visibility"] = treatment
                    settings["runtime"]["disable_enemy_ai"] = True
                    content = json.dumps(settings).encode()
                test.writestr(record, content)
        env = dict(os.environ, GOSHIP2000_DATA_DIR=name, TMPDIR=name, XDG_CONFIG_HOME=name)
        env["XDG_CACHE_HOME"] = str(install / "cache")
        args = [binary, "dev", "-scenario", f"visibility-{world}-{lighting}", "-app-dir", session,
                "-assets", package / "assets"]
        if capture is not None:
            args += ["-headless", "-frame", session / "capture.png"]
        print(f"Visibility comparison · {world} · {lighting} · {treatment}", flush=True)
        result = subprocess.run(args, env=env, cwd=package, check=False).returncode
        if capture is not None and result == 0:
            shutil.copyfile(session / "capture.png", capture)
            shutil.copyfile(session / "dev-output/scenario.json", capture.with_suffix(".json"))
        return result


def main():
    parser = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    parser.add_argument("--list", action="store_true", help="Print the scenario CSV")
    parser.add_argument("--install", type=Path, default=os.environ.get("GOSHIP_VISIBILITY_INSTALL"))
    parser.add_argument("--theatre", choices=["EURO", "GULF", "PHIL", "ANTC"])
    parser.add_argument("--time", choices=["day", "night"])
    parser.add_argument("--visibility", choices=["Excellent", "Good", "Limited", "Poor"])
    parser.add_argument("--capture", type=Path, help="Save a deterministic .png and .json instead of flying")
    args = parser.parse_args()
    inventory = HERE / "scenarios.csv"
    if args.list:
        print(inventory.read_text(), end="")
        return 0
    if not args.install:
        parser.error("Pass --install or set GOSHIP_VISIBILITY_INSTALL (see README.md)")
    with inventory.open() as records:
        for row in csv.DictReader(records):
            if (row["theatre"], row["time"], row["visibility"]) == (args.theatre, args.time, args.visibility):
                return launch(row, args.install.resolve(), args.capture)
    parser.error("Supply --theatre, --time and --visibility or use --list")


if __name__ == "__main__":
    try:
        sys.exit(main())
    except (OSError, ValueError, KeyError, zipfile.BadZipFile) as error:
        sys.exit(str(error))
