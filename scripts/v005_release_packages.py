#!/usr/bin/env python3
"""Export tracked v0.0.5 sources and simulate a reversible local source switch."""

import argparse
import hashlib
import io
import json
import os
from pathlib import Path
import subprocess
import tempfile
import zipfile


WORKER_BASE = "e26a2e4"
WORKER_COMPOSE_BASE = "646e819"
CK_BASE = "12543c426842"


def git(repo, *args):
    return subprocess.check_output(["git", "-C", str(repo), *args])


def digest(blob):
    return hashlib.sha256(blob).hexdigest()


def archive(repo, revision, overlay=None):
    raw = git(repo, "archive", "--format=zip", revision)
    if overlay is None:
        return raw
    with io.BytesIO(raw) as stream:
        with zipfile.ZipFile(stream, "a", compression=zipfile.ZIP_DEFLATED) as zipped:
            if "docker-compose.core.yml" in zipped.namelist():
                raise ValueError("Worker baseline already contains Core Compose. Check the installed sources.")
            zipped.writestr("docker-compose.core.yml", overlay)
        return stream.getvalue()


def extract(blob, directory):
    with zipfile.ZipFile(io.BytesIO(blob)) as archive_file:
        root = directory.resolve()
        for item in archive_file.infolist():
            resolved = (root / item.filename).resolve()
            if root not in resolved.parents or item.filename.endswith((".sqlite3", ".db")):
                raise ValueError("Unexpected path or runtime database in source archive")
        archive_file.extractall(root)


def compose(directory, env, compose_file, extra=None):
    cmd = ["docker", "compose", "--project-name", "v005-package-lab",
           "--env-file", str(env), "-f", str(directory / compose_file)]
    if extra:
        cmd += ["-f", str(extra)]
    clean_env = {key: value for key, value in os.environ.items()
                 if not key.startswith(("MCP_", "WORKER_", "COMPOSE_", "DOCKER_"))}
    return json.loads(subprocess.check_output([*cmd, "config", "--format", "json"],
                                              cwd=directory, env=clean_env))


def simulate(baseline, candidate, override, component, service, compose_file):
    with tempfile.TemporaryDirectory(prefix="v005-package-") as target:
        root = Path(target)
        old, new, restored = (root / name for name in ("before", "candidate", "rollback"))
        for folder, blob in ((old, baseline), (new, candidate), (restored, baseline)):
            extract(blob, folder)
            # Only synthetic fixtures in the simulation. Nothing is mounted or started.
            (folder / "config.env").write_text("# source package simulation only\n", encoding="utf-8")
        env = root / "simulation.env"
        env.write_text("MCP_OAUTH_USERNAME=lab\nMCP_LAN_BIND_IP=127.0.0.1\n"
                       "WORKER_VERSION=0.0.5\nWORKER_IMAGE_TAG=v005-lab\n", encoding="utf-8")
        overlay_file = root / "rollback.override.yml"
        overlay_file.write_bytes(override)
        old_config = compose(old, env, compose_file)
        next_config = compose(new, env, compose_file)
        back_config = compose(restored, env, compose_file, overlay_file)
        mappings = [config["services"] for config in (old_config, next_config, back_config)]
        if any(set(mapping) != {service} for mapping in mappings):
            raise ValueError("Unexpected services in production Compose topology")
        for key in ("ports", "networks", "read_only", "cap_drop", "security_opt"):
            if mappings[0][service].get(key) != mappings[1][service].get(key):
                raise ValueError(f"{component}: unexpected candidate change to {key}")
        if not back_config["services"][service]["image"].endswith(":v005-predecessor-verified"):
            raise ValueError("Rollback does not select the retained-image placeholder")
        for filename in (compose_file, "Dockerfile"):
            if (old / filename).read_bytes() != (restored / filename).read_bytes():
                raise ValueError(f"{component}: rollback file differs from baseline")
        return {"source_switch": "verified", "services": [service],
                "compose": "baseline/candidate/rollback rendered; no start",
                "rollback_runtime_image": "verify against NAS before use"}


def bundle(output, repo, component, base_ref, service, compose_file, runtime_name, overlay=None):
    base = git(repo, "rev-parse", base_ref).decode().strip()
    head = git(repo, "rev-parse", "HEAD").decode().strip()
    baseline, candidate = archive(repo, base, overlay), archive(repo, head)
    override = f"services:\n  {service}:\n    image: {runtime_name}:v005-predecessor-verified\n".encode()
    proof = simulate(baseline, candidate, override, component, service, compose_file)
    meta = {"component": component, "recorded_production_source": base,
            "recorded_production_compose": WORKER_COMPOSE_BASE if overlay else base,
            "candidate_source": head, "production_image_id": None, "simulation": proof}
    for kind, blob in (("deployment", candidate), ("rollback", baseline)):
        manifest = {**meta, "kind": kind, "source_zip_sha256": digest(blob)}
        dest = output / f"v005-{component}-{kind}.zip"
        with zipfile.ZipFile(dest, "x", compression=zipfile.ZIP_DEFLATED) as z:
            z.writestr("source.zip", blob)
            z.writestr("manifest.json", json.dumps(manifest, indent=2) + "\n")
            if kind == "rollback":
                z.writestr("rollback-image.override.yml", override)
            z.writestr("READ-ME.txt", "Prepared source package. See docs/runbooks/V0_0_5_PACKAGES.md in Worker MCP.\n"
                       "Verified running NAS image ID and operator release approval are required before use.\n"
                       "Secrets, live data and production configuration are supplied separately by the operator.\n")
    return meta


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--worker", type=Path, required=True)
    parser.add_argument("--ck", type=Path, required=True)
    parser.add_argument("--output", type=Path, required=True)
    args = parser.parse_args()
    args.output.mkdir(parents=True, exist_ok=True)
    overlay = git(args.worker, "show", f"{WORKER_COMPOSE_BASE}:docker-compose.core.yml")
    results = (
        bundle(args.output, args.worker, "worker-mcp", WORKER_BASE, "worker-mcp",
               "docker-compose.core.yml", "worker-mcp", overlay),
        bundle(args.output, args.ck, "ck-mcp", CK_BASE, "mcp-server", "docker-compose.yml", "ck-mcp"),
    )
    print(json.dumps(results, indent=2))


if __name__ == "__main__":
    main()
