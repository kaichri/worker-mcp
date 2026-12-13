"""Messschritt 3 host driver: isolation, documented catalog gate, exactly one supervised inference.

Modes:
  check   isolation preflight only, no credential, no provider call
  dry     offline dry run of both harnesses (--network none, placeholder token), no provider call
  manual  masked credential prompt, catalog gate, then exactly one inference, no retry

The credential is passed to the container on stdin only. It never appears in argv, logs or output.
"""
import hashlib, json, sys, time
from pathlib import Path

HERE = Path(__file__).resolve().parent
ROOT = HERE.parent.parent
sys.path.insert(0, str(HERE.parent))
import live

IMAGE = 'worker-poc:qoder-1062-v002'
# Catalog candidate id and the documented model name that is actually requested.
MODEL_ID = 'qfmodel'
MODEL_NAME = 'Qwen3.8-Flash'
MODEL = MODEL_NAME
HOST_KIND = 'A'
# The pinned CLI 1.1.111 contacts center.qoder.sh for endpoint discovery and i18n, and probes the
# endpoints published there (api1/api2) before falling back to the default api.qoder.sh. All hosts
# were observed in the CLI's own request log of an unauthenticated diagnostic run.
ALLOWED_HOSTS = ['api.qoder.sh', 'api.qoder.com', 'api1.qoder.sh', 'api2.qoder.sh', 'center.qoder.sh']
live.HOSTS[HOST_KIND] = ALLOWED_HOSTS
PLACEHOLDER = 'dry-run-placeholder-token'
HARNESSES = ('step3-catalog.mjs', 'step3-infer.mjs')

LIMITS = ['--pull=never', '--rm', '--init', '--platform', 'linux/amd64', '--read-only',
          '--tmpfs', '/tmp:rw,noexec,nosuid,size=128m', '--user', '10001:10001', '--cap-drop', 'ALL',
          '--security-opt', 'no-new-privileges', '--pids-limit', '128', '--memory', '1024m',
          '--cpus', '1', '--log-driver', 'none']
live.limits = LIMITS
docker = live.docker
isolated = live.isolated


def sha256_file(path):
    h = hashlib.sha256()
    with open(path, 'rb') as fh:
        for chunk in iter(lambda: fh.read(1 << 20), b''):
            h.update(chunk)
    return h.hexdigest()


def mounts():
    args = []
    for name in HARNESSES:
        args += ['-v', f'{(HERE / name).as_posix()}:/opt/v002/{name}:ro']
    return args


def image_id():
    return docker('image', 'inspect', IMAGE, '--format', '{{.Id}}')


def run_harness(script, token, flags, timeout, extra_env=()):
    args = ['run', '-i', *LIMITS, *flags, *mounts(), '--env', f'STEP3_MODEL={MODEL}',
            *[arg for pair in extra_env for arg in ('--env', pair)],
            IMAGE, 'node', f'/opt/v002/{script}']
    started = time.time()
    result, rc = docker(*args, body=token.encode(), timeout=timeout, with_status=True)
    elapsed = round(time.time() - started, 3)
    if not result:
        raise SystemExit(f'{script}: no output (rc={rc}). Do not retry.')
    if token in result:
        raise SystemExit(f'{script}: credential appeared in captured output. Do not retry.')
    return json.loads(result), rc, elapsed


def sanitize(data):
    data = json.loads(json.dumps(data))
    for key in ('stdoutHead', 'stderrHead'):
        data.pop(key, None)
    return data


def ask():
    import tkinter as tk
    from tkinter.simpledialog import askstring
    root = tk.Tk()
    root.withdraw()
    root.attributes('-topmost', True)
    label = ('A · Qoder Lite – Messschritt 3\n'
             'Genau ein Qwen3.8-Flash-Auftrag, maximal 32 Output-Tokens.\n'
             'Der Token wird ausschliesslich per stdin an den Container uebergeben.\n'
             'Keine Zukaeufe, keine automatische Aufladung, keine parallele Nutzung.')
    value = askstring('Worker MCP · Messschritt 3', label + '\nBei fehlenden Voraussetzungen abbrechen.',
                      show='*', parent=root)
    root.destroy()
    return value


def envelope(mode):
    return {
        'mode': mode,
        'startedUtc': time.strftime('%Y-%m-%dT%H:%M:%SZ', time.gmtime()),
        'image': IMAGE,
        'imageId': image_id(),
        'limits': LIMITS,
        'harnessSha256': {name: sha256_file(HERE / name) for name in HARNESSES},
        'model': MODEL_NAME,
        'modelId': MODEL_ID,
    }


def write(path, payload):
    Path(path).write_text(json.dumps(payload, indent=2, ensure_ascii=True) + '\n', encoding='utf-8')


def main():
    mode = sys.argv[1] if len(sys.argv) > 1 else ''
    out_path = sys.argv[2] if len(sys.argv) > 2 else None
    if mode not in ('check', 'dry', 'diag', 'catalog', 'infer', 'manual'):
        raise SystemExit('usage: step3.py check|dry|diag|catalog|infer|manual [outfile]')

    if mode == 'check':
        with isolated(HOST_KIND):
            print(json.dumps({**envelope(mode), 'isolation': 'TLS OK, no default route, external DNS blocked'}, indent=2))
        return

    if mode == 'diag':
        payload = envelope(mode)
        payload['note'] = 'placeholder credential under the isolated network; no valid credential, no inference'
        with isolated(HOST_KIND) as flags:
            payload['isolation'] = 'preflight passed: no default route, external DNS blocked, TLS to allowed hosts only'
            catalog, rc, ms = run_harness('step3-catalog.mjs', PLACEHOLDER, flags, 90,
                                          extra_env=('STEP3_DUMP_LOG=1',))
            full_log = catalog.get('diagnostics', {}).pop('fullLog', None)
            if full_log and out_path:
                Path(out_path).with_suffix('.log').write_text(full_log, encoding='utf-8')
            payload['catalog'] = sanitize(catalog)
            payload['catalog']['hostWallSeconds'] = ms
            payload['catalog']['containerExit'] = rc
        if out_path:
            write(out_path, payload)
        print(json.dumps(payload, indent=2))
        return

    if mode == 'dry':
        flags = ['--network', 'none']
        payload = envelope(mode)
        payload['network'] = 'none'
        payload['catalog'], rc_cat, ms_cat = run_harness('step3-catalog.mjs', PLACEHOLDER, flags, 90)
        payload['catalog']['hostWallSeconds'] = ms_cat
        payload['infer'], rc_infer, ms_infer = run_harness('step3-infer.mjs', PLACEHOLDER, flags, 150)
        payload['infer']['hostWallSeconds'] = ms_infer
        payload['exitCodes'] = {'catalog': rc_cat, 'infer': rc_infer}
        if out_path:
            write(out_path, sanitize(payload))
        print(json.dumps(sanitize(payload), indent=2))
        return

    if mode in ('catalog', 'infer'):
        token = ask()
        if not token or any(ch.isspace() for ch in token):
            raise SystemExit('Cancelled. No call was sent.')
        payload = envelope(mode)
        with isolated(HOST_KIND) as flags:
            payload['isolation'] = 'preflight passed: no default route, external DNS blocked, TLS to allowed hosts only'
            if mode == 'catalog':
                data, rc, ms = run_harness('step3-catalog.mjs', token, flags, 90)
                payload['catalog'] = sanitize(data)
                payload['catalog']['hostWallSeconds'] = ms
                payload['catalog']['containerExit'] = rc
                if out_path:
                    write(out_path, payload)
                print(json.dumps(payload, indent=2))
                if not data.get('gate', {}).get('ok'):
                    raise SystemExit('Catalog gate closed: ' + str(data.get('gate', {}).get('reason')) + '. No inference was sent.')
                return
            data, rc, ms = run_harness('step3-infer.mjs', token, flags, 150)
            payload['infer'] = sanitize(data)
            payload['infer']['hostWallSeconds'] = ms
            payload['infer']['containerExit'] = rc
        if out_path:
            write(out_path, payload)
        print(json.dumps(payload, indent=2))
        return

    token = ask()
    if not token or any(ch.isspace() for ch in token):
        raise SystemExit('Cancelled. No call was sent.')
    payload = envelope(mode)
    with isolated(HOST_KIND) as flags:
        payload['isolation'] = 'preflight passed: no default route, external DNS blocked, TLS to allowed hosts only'
        catalog, rc_cat, ms_cat = run_harness('step3-catalog.mjs', token, flags, 90)
        payload['catalog'] = sanitize(catalog)
        payload['catalog']['hostWallSeconds'] = ms_cat
        payload['catalog']['containerExit'] = rc_cat
        if not catalog.get('gate', {}).get('ok'):
            if out_path:
                write(out_path, payload)
            raise SystemExit('Catalog gate closed: ' + str(catalog.get('gate', {}).get('reason')) + '. No inference was sent.')
        if catalog.get('selected') != MODEL_ID:
            if out_path:
                write(out_path, payload)
            raise SystemExit(f'Catalog selected {catalog.get("selected")}, expected {MODEL_ID}. No inference was sent.')
        infer, rc_infer, ms_infer = run_harness('step3-infer.mjs', token, flags, 150)
        payload['infer'] = sanitize(infer)
        payload['infer']['hostWallSeconds'] = ms_infer
        payload['infer']['containerExit'] = rc_infer
    if out_path:
        write(out_path, payload)
    print(json.dumps(payload, indent=2))


if __name__ == '__main__':
    main()
