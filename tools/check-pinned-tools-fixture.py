"""Verify generated mise pins and test three independent invalid copies."""

import base64
import hashlib
import re
import shutil
import subprocess
import sys
import tempfile
import tomllib
from pathlib import Path

EXACT = re.compile(r"[0-9]+\.[0-9]+\.[0-9]+")
CHECKSUM = re.compile(r"sha(?:256:[a-f0-9]{64}|512:[a-f0-9]{128})")


def require(condition, diagnostic):
    if not condition:
        raise ValueError(diagnostic)


def verify_packages(path, data):
    # Aube writes the packages mapping with each resolved key at indent two.
    # Read each complete entry so an integrity line cannot cover two packages.
    section = re.search(r"^packages:[ \t]*\n((?:[ \t].*\n|\n)+)", data, re.M)
    require(section, f"{path}: missing packages")
    entries = re.split(r"^  (\S[^\n]*):[ \t]*\n", section[1], flags=re.M)
    require(len(entries) > 1, f"{path}: no resolved packages")
    require(not entries[0].strip(), f"{path}: unexpected package syntax")
    for name, entry in zip(entries[1::2], entries[2::2], strict=True):
        sri = re.search(r"\bintegrity:[ \t]*[\x22\x27]?(sha512-[A-Za-z0-9+/]+={0,2})", entry)
        require(sri, f"{path}: {name} has no SHA-512 integrity")
        digest = base64.b64decode(sri[1].removeprefix("sha512-"), validate=True)
        require(len(digest) == 64, f"{path}: {name} has invalid SHA-512 integrity")


def verify_sidecar(project, tool, version, graph):
    directory = Path(graph.get("path", ""))
    require(directory.parts[:2] == (".mise", "locks")
            and len(directory.parts) == 4
            and directory.parts[2].startswith("npm-")
            and directory.parts[3] == version, f"{tool}: invalid sidecar path {directory}")
    path = project / directory / "aube-lock.yaml"
    raw = path.read_bytes().replace(b"\r\n", b"\n")
    digest = f"sha256:{hashlib.sha256(raw).hexdigest()}"
    require(graph.get("digest") == digest, f"{path}: digest differs from mise.lock")
    require((path.parent / "package.json").is_file(), f"{path.parent}/package.json: missing")
    verify_packages(path, raw.decode())


def verify(project):
    config = tomllib.loads((project / "mise.toml").read_text())
    lock = tomllib.loads((project / "mise.lock").read_text()).get("tools", {})
    require(EXACT.fullmatch(config.get("min_version", "")), "mise.toml: missing exact min_version")
    settings = config.get("settings", {})
    require(settings.get("locked") is True and settings.get("lockfile") is True,
            "mise.toml: lockfile and locked must both be true")
    tools = config.get("tools", {})
    require(tools, "mise.toml: no tools")
    npm = {}
    for tool, request in tools.items():
        version = request if isinstance(request, str) else request.get("version", "")
        require(EXACT.fullmatch(version), f"{tool}: expected an exact version, got {version}")
        entries = [entry for entry in lock.get(tool, []) if entry.get("version") == version]
        require(len(entries) == 1, f"{tool}: missing unique matching entry in mise.lock")
        entry = entries[0]
        require(version in entry.get("specifiers", [version]), f"{tool}: unexpected lock specifiers")
        if tool.startswith("npm:"):
            require(request.get("minimum_release_age", settings.get("minimum_release_age")) == "7d",
                    f"{tool}: expected a seven-day release age")
            require(request.get("allow_builds", False) is False, f"{tool}: install scripts are enabled")
            graph = entry.get("aube")
            require(graph, f"{tool}: no aube sidecar in mise.lock")
            verify_sidecar(project, tool, version, graph)
            npm[tool] = Path(graph["path"])
        else:
            platforms = [value for key, value in entry.items() if key.startswith("platforms.")]
            require(platforms, f"{tool}: no locked artifacts")
            for platform in platforms:
                require(platform.get("url") and CHECKSUM.fullmatch(platform.get("checksum", "")),
                        f"{tool}: locked artifact is missing its URL or checksum")
    return npm


def negative_controls(project):
    npm = verify(project)
    require(npm, "mise.toml: TypeScript fixture must declare an npm tool")
    tool = "npm:oxlint"
    require(tool in npm, f"mise.toml: {tool} is missing")
    quoted = f'"{tool}"'
    with tempfile.TemporaryDirectory() as directory:
        for case in ("range", "missing lock entry", "missing sidecar"):
            copy = Path(directory) / case
            copy.mkdir()
            for name in ("mise.toml", "mise.lock"):
                shutil.copy2(project / name, copy / name)
            shutil.copytree(project / ".mise", copy / ".mise")
            if case == "range":
                config = copy / "mise.toml"
                changed, count = re.subn(
                    rf"(?m)^{re.escape(quoted)}\s*=.*$",
                    f'{quoted} = "^1.0.0"', config.read_text())
                require(count == 1, f"{tool}: could not substitute the requested range")
                config.write_text(changed)
                expected = tool
            elif case == "missing lock entry":
                lock = copy / "mise.lock"
                changed, count = re.subn(
                    rf"(?ms)^\[\[tools\.{re.escape(quoted)}\]\].*?(?=^\[\[tools\.|\Z)",
                    "", lock.read_text())
                require(count == 1, f"{tool}: could not remove its lock entry")
                lock.write_text(changed)
                expected = tool
            else:
                shutil.rmtree(copy / npm[tool])
                expected = str(npm[tool] / "aube-lock.yaml")
            result = subprocess.run(
                [sys.executable, __file__, "--verify", str(copy)],
                capture_output=True, text=True, timeout=10, check=False)
            require(result.returncode != 0, f"{case}: invalid fixture passed")
            require(expected in result.stderr, f"{case}: wrong diagnostic: {result.stderr}")
            print(f"{case}: {result.stderr.strip()}")


if __name__ == "__main__":
    try:
        if sys.argv[1] == "--verify":
            verify(Path(sys.argv[2]))
        else:
            negative_controls(Path(sys.argv[1]))
    except (ValueError, OSError) as error:
        sys.exit(str(error))
