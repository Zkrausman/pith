"""Record a full, isolated Go race run. No raw test logs go in the receipt."""

import hashlib
import json
import os
import subprocess
import tempfile
from pathlib import Path

HERE = Path(__file__).resolve().parent
ROOT = HERE.parent
BINARY = Path(os.environ.get("PITH_EVAL_BINARY", ROOT / "pith")).resolve()
OUTPUT = Path(os.environ.get("PITH_EVAL_RESULTS", HERE / "results-summary.json"))


def main():
    os.umask(0o077)
    receipt = json.loads(OUTPUT.read_text()) if OUTPUT.exists() else {}
    receipt.pop("gates", None)
    receipt.pop("race", None)
    OUTPUT.write_text(json.dumps(receipt, sort_keys=True, indent=2) + "\n")
    cache = json.loads(
        subprocess.check_output(
            ["go", "env", "-json", "GOPATH", "GOCACHE", "GOMODCACHE", "GOROOT"], cwd=ROOT
        )
    )
    # Keep the toolchain selected by go.mod even when the system go launcher
    # defaults to an older version and the temporary home has no Go settings.
    go_bin = Path(cache.pop("GOROOT")) / "bin"
    with tempfile.TemporaryDirectory(prefix="pith-race-") as home:
        env = {
            **cache,
            "PATH": str(go_bin) + os.pathsep + os.environ["PATH"],
            "HOME": home,
            "PITH_STORAGE_PATH": home + "/db",
            "PITH_TEE_DIR": home + "/tee",
            "LANG": "C.UTF-8",
            "CGO_ENABLED": "1",
            "GOTOOLCHAIN": "local",
            "GOFLAGS": "-count=1 -p=3",
            "GOMAXPROCS": "3",
        }

        def go(*args):
            return subprocess.check_output(["go", *args], cwd=ROOT, env=env, text=True)

        build = Path(home) / "candidate"
        subprocess.run(
            [
                "go",
                "build",
                "-mod=readonly",
                "-buildvcs=false",
                "-trimpath",
                "-ldflags=-s -w",
                "-o",
                build,
                ".",
            ],
            cwd=ROOT,
            env={**env, "CGO_ENABLED": "0"},
            check=True,
        )
        sha = hashlib.sha256(build.read_bytes()).hexdigest()
        if sha != hashlib.sha256(BINARY.read_bytes()).hexdigest():
            raise SystemExit("Rebuild the candidate with the documented flags before testing.")
        packages = go(
            "list", "-f", "{{.ImportPath}} {{if or .TestGoFiles .XTestGoFiles}}tests{{end}}", "./..."
        ).splitlines()
        tested = {name.split()[0] for name in packages if name.endswith(" tests")}
        proc = subprocess.run(
            ["go", "test", "-race", "./..."],
            check=False,
            cwd=ROOT,
            env=env,
            text=True,
            stdout=subprocess.PIPE,
            stderr=subprocess.STDOUT,
        )
        print(proc.stdout, end="")
        proc.check_returncode()
        passed = {line.split()[1] for line in proc.stdout.splitlines() if line.startswith("ok ")}
        if tested != passed or "(cached)" in proc.stdout:
            raise SystemExit("incomplete or cached race test")
        receipt["race"] = {
            "binary_sha256": sha,
            "packages": len(packages),
            "tested": len(tested),
            "passed": len(passed),
            "go": go("env", "GOVERSION").strip(),
            "os": go("env", "GOOS").strip(),
            "arch": go("env", "GOARCH").strip(),
        }
    OUTPUT.write_text(json.dumps(receipt, sort_keys=True, indent=2) + "\n")


if __name__ == "__main__":
    main()
