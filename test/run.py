"""Run the separated Go test suites without copying tests into production directories."""

import argparse
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile


ROOT = Path(__file__).resolve().parents[1]


def go_command():
    configured = os.environ.get("GO_BINARY")
    if configured:
        return configured
    installed = shutil.which("go")
    if installed:
        return installed
    raise SystemExit("Go is required; install it on PATH or set GO_BINARY.")


def run_go(extra, *, internal_only=False):
    replacements = {}
    for source in sorted((ROOT / "test/_go").rglob("*_test.go")):
        virtual = ROOT / source.relative_to(ROOT / "test/_go")
        if virtual.exists():
            raise SystemExit(f"Test overlay would replace a real file: {virtual}")
        replacements[str(virtual)] = str(source)
    env = os.environ.copy()
    env.setdefault("GOTOOLCHAIN", "local")
    env.setdefault("GOTELEMETRY", "off")
    with tempfile.TemporaryDirectory(prefix="solis-test-") as temporary:
        temp_root = Path(temporary)
        for key, folder in (("GOCACHE", "go-build"), ("GOMODCACHE", "go-mod"), ("TMPDIR", "tmp")):
            if not env.get(key):
                path = temp_root / folder
                path.mkdir(exist_ok=True)
                env[key] = str(path)
        overlay = temp_root / "overlay.json"
        overlay.write_text(json.dumps({"Replace": replacements}))
        packages = ["./engine", "./cmd/solis-score", "./cmd/solis-live-service"]
        if not internal_only:
            packages.append("./test/acceptance")
        return subprocess.call([go_command(), "test", f"-overlay={overlay}", *extra, *packages], cwd=ROOT, env=env)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("suite", nargs="?", choices=("all", "go", "go-internal"), default="go")
    args, extra = parser.parse_known_args()
    if extra[:1] == ["--"]:
        extra = extra[1:]
    return run_go(extra, internal_only=args.suite == "go-internal")


if __name__ == "__main__":
    raise SystemExit(main())
