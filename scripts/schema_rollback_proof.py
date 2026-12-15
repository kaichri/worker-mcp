#!/usr/bin/env python3
"""Offline cross-version proof with the real v0.0.5 and current binaries.

The old binary writes schema 2. The new binary migrates to schema 3, which the
old binary rejects. The new downgrade command must create a verified backup and
make the same database readable by the old binary without losing rows, after
which the new binary upgrades again idempotently.

Usage: python scripts/schema_rollback_proof.py [old-git-revision]
"""
import contextlib
import io
import os
from pathlib import Path
import sqlite3
import subprocess
import sys
import tarfile
import tempfile

ROOT = Path(__file__).resolve().parents[1]
OLD_REVISION = sys.argv[1] if len(sys.argv) > 1 else "07063f3"


def run(*args, cwd=None, expect=0):
    result = subprocess.run(args, cwd=cwd, stdout=subprocess.PIPE, stderr=subprocess.STDOUT,
                            text=True)
    if expect is not None and result.returncode != expect:
        raise SystemExit("command failed (%d): %s\n%s" % (
            result.returncode, " ".join(str(a) for a in args), result.stdout))
    return result


def build_old(directory):
    archive = subprocess.run(["git", "archive", "--format=tar", OLD_REVISION], cwd=ROOT,
                             check=True, stdout=subprocess.PIPE).stdout
    source = directory / "old-src"
    source.mkdir()
    with tarfile.open(fileobj=io.BytesIO(archive)) as bundle:
        if hasattr(tarfile, "data_filter"):
            bundle.extractall(source, filter="data")
        else:
            bundle.extractall(source)
    binary = directory / "worker-old.exe"
    run("go", "build", "-o", str(binary), "./cmd/worker-mcp", cwd=source)
    return binary


def seed_v2(path):
    con = sqlite3.connect(path)
    try:
        con.executescript("""
INSERT INTO requests(client, request_id, fingerprint, profile, data_class, cloud_allowed,
    status, created_at, updated_at)
VALUES ('codex', 'req-old', 'fp', 'default', 'synthetic', 0, 'completed',
    '2026-12-14T10:00:00Z', '2026-12-14T10:00:05Z');
INSERT INTO attempts(request_pk, attempt_no, provider, requested_model, actual_model,
    state, bound_nano, reported_nano, cost_source, input_tokens, output_tokens,
    overrun, sent_at, finished_at, duration_ms, result_json)
VALUES (1, 1, 'mock', 'm', 'm', 'booked', 1000, 400, 'reported', 10, 20, 0,
    '2026-12-14T10:00:01Z', '2026-12-14T10:00:05Z', 4000, '{}');
INSERT INTO reservations(attempt_pk, window, unit, amount, state, created_at, updated_at)
VALUES (1, '2026-12', 'nano_usd', 400, 'booked', '2026-12-14T10:00:00Z', '2026-12-14T10:00:05Z');
""")
        con.commit()
    finally:
        con.close()


def main():
    with tempfile.TemporaryDirectory() as raw:
        directory = Path(raw)
        old = build_old(directory)
        new = directory / "worker-new.exe"
        run("go", "build", "-o", str(new), "./cmd/worker-mcp", cwd=ROOT)
        database = directory / "worker.sqlite3"

        created = run(old, "verify", str(database))
        assert "schema_version=2" in created.stdout
        seed_v2(database)
        migrated = run(new, "verify", str(database))
        assert "schema_version=3" in migrated.stdout and "requests=1" in migrated.stdout
        rejected = run(old, "verify", str(database), expect=1)
        assert "newer than supported" in rejected.stdout
        downgraded = run(new, "downgrade", str(database))
        assert "schema_version=2 changed=true" in downgraded.stdout
        backup = next(directory.glob("worker.sqlite3.schema3-*.backup"))
        with contextlib.closing(sqlite3.connect(backup)) as check:
            assert check.execute("SELECT MAX(version) FROM schema_version").fetchone()[0] == 3
            assert check.execute("PRAGMA integrity_check").fetchone()[0] == "ok"
        readable = run(old, "verify", str(database))
        assert "schema_version=2" in readable.stdout
        assert "requests=1" in readable.stdout and "attempts_booked=1" in readable.stdout
        upgraded = run(new, "verify", str(database))
        assert "schema_version=3" in upgraded.stdout and "requests=1" in upgraded.stdout
        assert "attempts_booked=1" in upgraded.stdout
        print("cross-version schema rollback proof passed: old revision %s, backup %s"
              % (OLD_REVISION, backup.name))


if __name__ == "__main__":
    main()
