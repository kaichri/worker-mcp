// Step 3 pre-check: documented catalog query only. No prompt, no inference, no model call.
// The token arrives on stdin and is passed to the child environment only.
import { spawn } from 'node:child_process';
import { createHash } from 'node:crypto';
import { createReadStream, mkdirSync, readFileSync, readdirSync, statSync } from 'node:fs';

const CLI = '/opt/qodercli';
const PIN = '/opt/v002/qoder-pin.json';
const SETTINGS = '/opt/v002/settings.pinned.json';
const HOME = '/tmp/qoder-home';
const CONFIG = '/tmp/qoder-config';
const WORK = '/tmp/qoder-catalog';
// --list-models prints display names only; ids are not part of the documented text output.
const CANDIDATES = [
  { id: 'qfmodel', names: ['Qwen3.8-Flash'] },
  { id: 'xmodel', names: ['MiMo-V2.6-Pro'] },
];
const MAX_BYTES = 262144;
const CALL_TIMEOUT_MS = 15000;

const FORBIDDEN_ENV = [
  'QODER_PERSONAL_ACCESS_TOKEN',
  'QODER_SESSION_ID',
  'QODER_SESSION_NAME',
  'QODER_APPEND_SYSTEM_PROMPT',
  'QODER_MEMORY',
  'QODER_MEMORY_USER',
  'QODER_MCP_LAZY',
  'HTTP_PROXY',
  'HTTPS_PROXY',
  'http_proxy',
  'https_proxy',
  'NO_PROXY',
  'no_proxy',
  'NODE_EXTRA_CA_CERTS',
  'SSL_CERT_FILE',
  'NODE_OPTIONS',
];

const out = { stage: 'catalog', inference: false };
if (process.stdin.isTTY) {
  console.error('STOP: token must be piped, not typed into a terminal');
  process.exit(2);
}
const token = readFileSync(0, 'utf8').trim();
if (!token || /\s/.test(token)) {
  console.error('STOP: no usable token on stdin');
  process.exit(2);
}
const scrub = (s) => String(s).split(token).join('[REDACTED]');
const clean = (s) => scrub(s).replace(/\x1b\[[0-9;]*m/g, '');
out.tokenLength = token.length;

out.uid = process.getuid();
out.platform = `${process.platform}/${process.arch}`;
out.envNames = Object.keys(process.env).sort();
out.forbiddenEnvPresent = FORBIDDEN_ENV.filter((n) => n in process.env);

const pin = JSON.parse(readFileSync(PIN, 'utf8'));
const hash = createHash('sha256');
for await (const chunk of createReadStream(CLI)) hash.update(chunk);
out.cliSha256 = hash.digest('hex');
out.pinOk = out.cliSha256 === pin.cli.binarySha256;
if (!out.pinOk) {
  console.error('STOP: pinned CLI checksum mismatch');
  process.exit(3);
}

for (const dir of [HOME, CONFIG, WORK]) mkdirSync(dir, { recursive: true, mode: 0o700 });
out.workdirEntriesBefore = readdirSync(WORK);

const childEnv = {
  PATH: '/usr/local/bin:/usr/bin:/bin',
  HOME,
  XDG_CONFIG_HOME: `${HOME}/config`,
  XDG_CACHE_HOME: `${HOME}/cache`,
  XDG_STATE_HOME: `${HOME}/state`,
  LANG: 'C.UTF-8',
  QODER_CONFIG_DIR: CONFIG,
  QODER_WORKING_DIR: WORK,
  QODER_MODEL: 'qfmodel',
  QODER_SUBAGENT_MODEL: 'qfmodel',
  QODER_PERMISSION_MODE: 'dont_ask',
  QODER_PROGRAM_STATUS: '0',
  QODER_FEATURE_WORKFLOWS_DISABLE: '1',
  QODER_PERSONAL_ACCESS_TOKEN: token,
};

const FORBIDDEN_CHILD_ENV = [
  'QODER_SESSION_ID',
  'QODER_SESSION_NAME',
  'QODER_APPEND_SYSTEM_PROMPT',
  'QODER_MEMORY',
  'QODER_MEMORY_USER',
  'QODER_MCP_LAZY',
  'QODER_CLI_MIRROR',
  'QODER_SKIP_CHECKSUM',
  'QODER_INSTALL_BUNDLED_CLI',
  'HTTP_PROXY',
  'HTTPS_PROXY',
  'http_proxy',
  'https_proxy',
  'NO_PROXY',
  'no_proxy',
  'NODE_EXTRA_CA_CERTS',
  'SSL_CERT_FILE',
  'NODE_OPTIONS',
];

function childEnvFacts(pid) {
  try {
    const raw = readFileSync(`/proc/${pid}/environ`, 'utf8');
    const entries = raw.split('\0').filter(Boolean);
    const names = entries.map((e) => e.split('=')[0]).sort();
    return {
      names,
      tokenPresent: entries.includes(`QODER_PERSONAL_ACCESS_TOKEN=${token}`),
      forbiddenPresent: FORBIDDEN_CHILD_ENV.filter((n) => names.includes(n)),
    };
  } catch (e) {
    return { error: String(e.message) };
  }
}

function call(extraArgs) {
  return new Promise((resolve) => {
    const args = ['--list-models', '--config-dir', CONFIG, '--setting-sources', '', '--settings', SETTINGS, ...extraArgs];
    const t0 = performance.now();
    const child = spawn(CLI, args, { cwd: WORK, stdio: ['ignore', 'pipe', 'pipe'], env: childEnv });
    const envFacts = child.pid ? childEnvFacts(child.pid) : { error: 'no pid' };
    let stdout = '';
    let stderr = '';
    let overflow = false;
    const timer = setTimeout(() => child.kill('SIGKILL'), CALL_TIMEOUT_MS);
    child.stdout.on('data', (b) => {
      stdout += b;
      if (stdout.length > MAX_BYTES) {
        overflow = true;
        child.kill('SIGKILL');
      }
    });
    child.stderr.on('data', (b) => {
      stderr += b;
      if (stderr.length > MAX_BYTES) child.kill('SIGKILL');
    });
    child.once('error', (e) => {
      clearTimeout(timer);
      resolve({ exit: null, signal: null, ms: Math.round(performance.now() - t0), error: clean(e.message), env: envFacts, stdout, stderr, overflow });
    });
    child.once('close', (code, signal) => {
      clearTimeout(timer);
      resolve({ exit: code, signal, ms: Math.round(performance.now() - t0), env: envFacts, stdout, stderr, overflow });
    });
  });
}

function listJsonEntries(data) {
  if (Array.isArray(data)) return data;
  if (data && typeof data === 'object') {
    for (const key of ['models', 'data', 'items', 'list']) {
      if (Array.isArray(data[key])) return data[key];
    }
  }
  return null;
}

function describeEntry(entry) {
  if (typeof entry === 'string') return { value: entry };
  if (!entry || typeof entry !== 'object') return null;
  const value = entry.value ?? entry.modelId ?? entry.id ?? entry.model ?? null;
  return {
    value: typeof value === 'string' ? value : null,
    displayName: typeof entry.displayName === 'string' ? entry.displayName : typeof entry.name === 'string' ? entry.name : null,
    isEnabled: typeof entry.isEnabled === 'boolean' ? entry.isEnabled : null,
    isFree: typeof entry.isFree === 'boolean' ? entry.isFree : null,
    priceFactor: typeof entry.priceFactor === 'number' ? entry.priceFactor : null,
    supportsDisabled: typeof entry.supportsDisabled === 'boolean' ? entry.supportsDisabled : null,
    promotionActive: typeof entry.promotion?.active === 'boolean' ? entry.promotion.active : null,
  };
}

const textRun = await call([]);
const jsonRun = await call(['-o', 'json']);

const text = clean(textRun.stdout);
const textLines = text.split('\n').filter((l) => l.trim());
const factorPattern = /(\d+(?:[.,]\d+)?)\s*[x×]/;

const evidence = {};
for (const candidate of CANDIDATES) {
  const needles = [candidate.id, ...candidate.names].map((s) => s.toLowerCase());
  const lines = textLines.filter((l) => needles.some((n) => l.toLowerCase().includes(n))).slice(0, 5);
  const factorFromText = lines.map((l) => {
    const m = l.match(factorPattern);
    return m ? Number(m[1].replace(',', '.')) : null;
  }).find((v) => v !== null) ?? null;
  evidence[candidate.id] = {
    displayNames: candidate.names,
    idPresentInText: textLines.some((l) => l.toLowerCase().includes(candidate.id)),
    textPresent: lines.length > 0,
    textLines: lines.map((l) => l.slice(0, 300)),
    factorFromText,
  };
}
out.catalogLines = textLines.slice(0, 100);

let jsonParsed = false;
let jsonEntryCount = null;
try {
  const data = JSON.parse(clean(jsonRun.stdout));
  const list = listJsonEntries(data);
  jsonParsed = Array.isArray(list);
  if (jsonParsed) {
    jsonEntryCount = list.length;
    for (const candidate of CANDIDATES) {
      const entry = list.map(describeEntry).find((e) => e && e.value === candidate.id) ?? null;
      evidence[candidate.id].jsonPresent = Boolean(entry);
      evidence[candidate.id].json = entry;
    }
  }
} catch {
  jsonParsed = false;
}

out.calls = [
  {
    form: 'text',
    exit: textRun.exit,
    signal: textRun.signal,
    ms: textRun.ms,
    stdoutBytes: textRun.stdout.length,
    stderrBytes: textRun.stderr.length,
    overflow: textRun.overflow,
    tokenInStdout: textRun.stdout.includes(token),
    tokenInStderr: textRun.stderr.includes(token),
    loginRequired: /not logged in/i.test(textRun.stdout + textRun.stderr),
    lineCount: textLines.length,
    stdoutText: clean(textRun.stdout).slice(0, 4000),
    stderrText: clean(textRun.stderr).slice(0, 1000),
    childEnv: textRun.env,
  },
  {
    form: 'json',
    exit: jsonRun.exit,
    signal: jsonRun.signal,
    ms: jsonRun.ms,
    stdoutBytes: jsonRun.stdout.length,
    stderrBytes: jsonRun.stderr.length,
    overflow: jsonRun.overflow,
    tokenInStdout: jsonRun.stdout.includes(token),
    tokenInStderr: jsonRun.stderr.includes(token),
    loginRequired: /not logged in/i.test(jsonRun.stdout + jsonRun.stderr),
    jsonParsed,
    jsonEntryCount,
    stdoutText: clean(jsonRun.stdout).slice(0, 4000),
    stderrText: clean(jsonRun.stderr).slice(0, 1000),
    childEnv: jsonRun.env,
  },
];

let selected = null;
for (const candidate of CANDIDATES) {
  const e = evidence[candidate.id];
  const present = e.textPresent || e.jsonPresent === true;
  const enabled = e.json?.isEnabled ?? null;
  if (present && enabled !== false) {
    selected = candidate.id;
    break;
  }
}
const selectedEvidence = selected ? evidence[selected] : null;
out.evidence = evidence;
out.selected = selected;
out.factor = selectedEvidence ? selectedEvidence.json?.priceFactor ?? selectedEvidence.factorFromText ?? null : null;
out.factorSource = selectedEvidence
  ? selectedEvidence.json?.priceFactor != null
    ? 'cli-json'
    : selectedEvidence.factorFromText != null
      ? 'cli-text'
      : 'unavailable'
  : null;
out.enabledEvidence = selectedEvidence ? selectedEvidence.json?.isEnabled ?? null : null;
out.gate = selected
  ? {
      ok: true,
      reason: 'candidate present in the documented catalog output',
      matchedDisplayName: selectedEvidence.displayNames[0],
      idInCatalogText: selectedEvidence.idPresentInText,
      multiplierNote:
        'the documented --list-models text output contains no model ids and no credit multiplier; the multiplier is not obtainable through this interface',
    }
  : { ok: false, reason: 'no allowed candidate present in the catalog output; do not send' };

if (out.calls.some((c) => c.tokenInStdout || c.tokenInStderr)) {
  out.gate = { ok: false, reason: 'token appeared in captured output; do not send' };
}

const runtime = [];
for (const entry of readdirSync('/proc')) {
  if (!/^\d+$/.test(entry)) continue;
  try {
    const status = readFileSync(`/proc/${entry}/status`, 'utf8');
    const comm = (status.match(/^Name:\s+(.+)$/m) || [])[1] ?? '';
    if (!/qoder|bun/i.test(comm)) continue;
    runtime.push({ pid: Number(entry), comm });
  } catch {}
}
out.post = {
  runtimeProcesses: runtime,
  authPayloadPaths: readdirSync('/tmp').filter((n) => n.startsWith('qoder-sdk-auth-')).map((n) => `/tmp/${n}`),
  workdirEntries: readdirSync(WORK),
  configEntries: readdirSync(CONFIG),
  configTree: tree(CONFIG),
  homeTree: tree(HOME),
};

const tokenFiles = [];
function runDirExcerpts() {
  const runsRoot = `${CONFIG}/logs/runs`;
  let dirs = [];
  try {
    dirs = readdirSync(runsRoot).sort();
  } catch {
    return { runs: [], excerpts: [], signals: [] };
  }
  const excerpts = [];
  const signals = [];
  const hosts = new Set();
  const requests = [];
  const pattern = /error|fail|status|discovery|elect|auth|endpoint|http|region|outcome|reject|token|unauthor|forbidden|dns|fetch/i;
  for (const dir of dirs) {
    for (const name of ['manifest.json', 'qodercli.log']) {
      const path = `${runsRoot}/${dir}/${name}`;
      try {
        const text = readFileSync(path, 'utf8');
        excerpts.push({
          path,
          bytes: text.length,
          tokenPresent: text.includes(token),
          tail: name === 'qodercli.log' ? clean(text).slice(-1500) : clean(text).slice(0, 1500),
        });
        if (name !== 'qodercli.log') continue;
        const seen = new Set();
        for (const line of text.split('\n')) {
          const urlMatch = line.match(/url=(https?:\/\/[^\s]+)/);
          if (urlMatch) {
            try {
              hosts.add(new URL(urlMatch[1]).host);
            } catch {}
          }
          const req = line.match(/operation=(\S+) method=(\S+) host=(\S+) path=(\S+) status=(\S+)/);
          if (req && requests.length < 80) {
            requests.push({ operation: req[1], method: req[2], host: req[3], path: req[4], status: req[5] });
          }
          if (!pattern.test(line)) continue;
          const cleaned = clean(line).slice(0, 400);
          if (seen.has(cleaned)) continue;
          seen.add(cleaned);
          if (signals.length < 120) signals.push(cleaned);
        }
      } catch {}
    }
  }
  return { runs: dirs, excerpts, signals, hosts: [...hosts].sort(), requests };
}
out.diagnostics = runDirExcerpts();
if (process.env.STEP3_DUMP_LOG === '1') {
  const parts = [];
  for (const dir of out.diagnostics.runs) {
    const path = `${CONFIG}/logs/runs/${dir}/qodercli.log`;
    try {
      parts.push(`===== ${dir} =====\n${clean(readFileSync(path, 'utf8'))}`);
    } catch {}
  }
  out.diagnostics.fullLog = parts.join('\n').slice(0, 400000);
}
function tree(dir, acc = []) {
  let entries = [];
  try {
    entries = readdirSync(dir, { withFileTypes: true });
  } catch {
    return acc;
  }
  for (const entry of entries) {
    const path = `${dir}/${entry.name}`;
    let mode = null;
    let bytes = null;
    try {
      const st = statSync(path);
      mode = (st.mode & 0o7777).toString(8);
      bytes = st.isFile() ? st.size : null;
    } catch {}
    acc.push({ path, type: entry.isDirectory() ? 'dir' : entry.isSymbolicLink() ? 'link' : 'file', mode, bytes });
    if (entry.isDirectory()) tree(path, acc);
  }
  return acc;
}
const walk = (dir) => {
  let entries = [];
  try {
    entries = readdirSync(dir, { withFileTypes: true });
  } catch {
    return;
  }
  for (const entry of entries) {
    const path = `${dir}/${entry.name}`;
    if (entry.isDirectory()) walk(path);
    else if (entry.isFile()) {
      try {
        if (statSync(path).size < 4 * 1024 * 1024 && readFileSync(path, 'utf8').includes(token)) tokenFiles.push(path);
      } catch {}
    }
  }
};
walk(CONFIG);
walk(HOME);
out.post.tokenInPrivateFiles = tokenFiles;

console.log(JSON.stringify(out));
