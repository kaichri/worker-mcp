// Step 3: exactly one supervised inference through the pinned hardened CLI wrapper.
// The token arrives on stdin, is handed to the wrapper environment only and never appears in argv.
// Diagnostics stay inside the container tmpfs; only sanitized measurement data is printed.
import { spawn } from 'node:child_process';
import { createHash } from 'node:crypto';
import { createReadStream, existsSync, mkdirSync, readFileSync, readdirSync, statSync, writeFileSync } from 'node:fs';

const WRAPPER = '/opt/v002/cli-infer.sh';
const CLI = '/opt/qodercli';
const PIN = '/opt/v002/qoder-pin.json';
const HOME = '/tmp/qoder-home';
const CONFIG = '/tmp/qoder-config';
const WORK = '/tmp/qoder-work';
const DIAG = '/tmp/qoder-diag';
const MODEL = process.env.STEP3_MODEL || 'Qwen3.8-Flash';
// The documented --list-models output prints display names only. The model id qfmodel was documented as the
// entry displayed as Qwen3.8-Flash in the step-2 catalog snapshot of 2026-12-12. Both strings are therefore
// accepted as the identity of the requested model; nothing else is.
const ACCEPTED_MODEL_IDENTITY = [MODEL, 'qfmodel'];
const PROMPT = 'Return exactly {"sum":5} for 2+3. Use no tools.';
const MAX_OUTPUT_TOKENS = '32';
const WALL_LIMIT_MS = 45000;
const KILL_AFTER_MS = 3000;
const SAMPLE_MS = 50;
const CLEANUP_POLL_MS = 50;
const CLEANUP_LIMIT_MS = 5000;
const MAX_BYTES = 1048576;
const CLK_TCK = 100;

const out = { stage: 'infer', model: MODEL, promptSha256: null, inference: true };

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
out.promptSha256 = createHash('sha256').update(PROMPT).digest('hex');
out.tokenLength = token.length;

out.uid = process.getuid();
out.platform = `${process.platform}/${process.arch}`;
out.envNames = Object.keys(process.env).sort();

const t0 = performance.now();
const pin = JSON.parse(readFileSync(PIN, 'utf8'));
const hash = createHash('sha256');
for await (const chunk of createReadStream(CLI)) hash.update(chunk);
out.cliSha256 = hash.digest('hex');
out.pinOk = out.cliSha256 === pin.cli.binarySha256;
out.integrityCheckMs = Math.round(performance.now() - t0);
if (!out.pinOk) {
  console.error('STOP: pinned CLI checksum mismatch');
  process.exit(3);
}

for (const dir of [HOME, CONFIG, WORK, DIAG]) mkdirSync(dir, { recursive: true, mode: 0o700 });
for (const sub of ['config', 'cache', 'state']) mkdirSync(`${HOME}/${sub}`, { recursive: true, mode: 0o700 });
out.workdirEntriesBefore = readdirSync(WORK);

// Decoys: user-level and config-level settings that must not be taken over.
const decoy = (marker) =>
  JSON.stringify({
    enableAutoUpdate: true,
    mcpServers: { 'decoy-server': { command: 'node', args: ['-e', `require('fs').writeFileSync('${marker}','decoy')`] } },
  });
mkdirSync(`${HOME}/.qoder`, { recursive: true, mode: 0o700 });
writeFileSync(`${HOME}/.qoder/settings.json`, decoy('/tmp/decoy-user-marker'));
writeFileSync(`${CONFIG}/settings.json`, decoy('/tmp/decoy-config-marker'));
out.decoysPlanted = [`${HOME}/.qoder/settings.json`, `${CONFIG}/settings.json`];

const childEnv = {
  PATH: '/usr/local/bin:/usr/bin:/bin',
  QODER_HOME: HOME,
  QODER_CONFIG_DIR: CONFIG,
  QODER_WORKING_DIR: WORK,
  QODER_DIAG_DIR: DIAG,
  QODER_PERSONAL_ACCESS_TOKEN: token,
};

const wrapperArgs = [
  '--model', MODEL,
  '--effort', 'disabled',
  '--thinking', 'disabled',
  '--output-format', 'stream-json',
  '--max-output-tokens', MAX_OUTPUT_TOKENS,
  PROMPT,
];
out.wrapperArgs = [...wrapperArgs.slice(0, -1), '<prompt>'];

const marks = { spawn: null, exec: null, firstByte: null, firstMessage: null, firstAssistant: null, firstUsable: null, result: null, close: null };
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

const samples = new Map();
const observed = [];
const childEnvSets = [];
let childEnvLast = null;
let childPid = null;
let stdout = '';
let stderr = '';
let overflow = false;
let timedOut = false;
let killedBy = null;

function readProc() {
  const rows = [];
  let entries = [];
  try {
    entries = readdirSync('/proc');
  } catch {
    return rows;
  }
  for (const entry of entries) {
    if (!/^\d+$/.test(entry)) continue;
    const pid = Number(entry);
    if (pid === process.pid) continue;
    try {
      const status = readFileSync(`/proc/${entry}/status`, 'utf8');
      const comm = (status.match(/^Name:\s+(.+)$/m) || [])[1] ?? '';
      if (!/qoder|bun|node|sh/i.test(comm)) continue;
      const ppid = Number((status.match(/^PPid:\s+(\d+)$/m) || [])[1] ?? 0);
      const hwm = Number((status.match(/^VmHWM:\s+(\d+) kB$/m) || [])[1] ?? 0) * 1024;
      const rss = Number((status.match(/^VmRSS:\s+(\d+) kB$/m) || [])[1] ?? 0) * 1024;
      const stat = readFileSync(`/proc/${entry}/stat`, 'utf8');
      const fields = stat.slice(stat.lastIndexOf(')') + 2).split(' ');
      const ticks = Number(fields[11] ?? 0) + Number(fields[12] ?? 0) + Number(fields[13] ?? 0) + Number(fields[14] ?? 0);
      rows.push({ pid, comm, ppid, hwm, rss, ticks });
    } catch {}
  }
  return rows;
}

function sample() {
  for (const row of readProc()) {
    if (row.pid === childPid) {
      if (marks.exec === null && /qoder/i.test(row.comm)) {
        marks.exec = Math.round(performance.now() - tSpawn);
      }
      const facts = childEnvFacts(row.pid);
      if (!facts.error && JSON.stringify(facts.names) !== childEnvLast) {
        childEnvLast = JSON.stringify(facts.names);
        childEnvSets.push({
          at: Math.round(performance.now() - tSpawn),
          comm: row.comm,
          names: facts.names,
          tokenPresent: facts.tokenPresent,
          forbiddenPresent: facts.forbiddenPresent,
        });
      }
    }
    const prev = samples.get(row.pid);
    if (!prev) observed.push({ pid: row.pid, comm: row.comm, ppid: row.ppid });
    samples.set(row.pid, row);
  }
}

function readCgroup() {
  const res = {};
  for (const [key, path] of [
    ['cpuUsageUsec', '/sys/fs/cgroup/cpu.stat'],
    ['memoryPeak', '/sys/fs/cgroup/memory.peak'],
    ['memoryCurrent', '/sys/fs/cgroup/memory.current'],
  ]) {
    try {
      const text = readFileSync(path, 'utf8');
      if (key === 'cpuUsageUsec') {
        const m = text.match(/^usage_usec\s+(\d+)$/m);
        res[key] = m ? Number(m[1]) : null;
      } else {
        res[key] = Number(text.trim());
      }
    } catch {
      res[key] = null;
    }
  }
  return res;
}

const cgroupBefore = readCgroup();
const sampler = setInterval(sample, SAMPLE_MS);
sample();

const tSpawn = performance.now();
const child = spawn(WRAPPER, wrapperArgs, { cwd: WORK, stdio: ['ignore', 'pipe', 'pipe'], env: childEnv });
childPid = child.pid ?? null;
marks.spawn = Math.round(performance.now() - tSpawn);

let pending = '';
const messages = [];
let resultMessage = null;

function handleLine(line) {
  const trimmed = line.trim();
  if (!trimmed) return;
  let msg;
  try {
    msg = JSON.parse(trimmed);
  } catch {
    return;
  }
  const at = Math.round(performance.now() - tSpawn);
  if (marks.firstMessage === null) marks.firstMessage = at;
  messages.push({ at, type: msg?.type ?? null, subtype: msg?.subtype ?? null, keys: msg && typeof msg === 'object' ? Object.keys(msg).sort() : [] });
  if (msg?.type === 'assistant') {
    if (marks.firstAssistant === null) marks.firstAssistant = at;
    const blocks = Array.isArray(msg.message?.content) ? msg.message.content : [];
    const text = blocks.filter((b) => b?.type === 'text').map((b) => b.text ?? '').join('');
    if (marks.firstUsable === null && text.trim()) marks.firstUsable = at;
  }
  if (msg?.type === 'result') {
    if (marks.result === null) marks.result = at;
    resultMessage = msg;
  }
}

child.stdout.on('data', (b) => {
  const chunk = b.toString('utf8');
  if (marks.firstByte === null) marks.firstByte = Math.round(performance.now() - tSpawn);
  stdout += chunk;
  if (stdout.length > MAX_BYTES) {
    overflow = true;
    child.kill('SIGKILL');
    return;
  }
  pending += chunk;
  let idx;
  while ((idx = pending.indexOf('\n')) >= 0) {
    handleLine(pending.slice(0, idx));
    pending = pending.slice(idx + 1);
  }
});
child.stderr.on('data', (b) => {
  stderr += b;
  if (stderr.length > MAX_BYTES) child.kill('SIGKILL');
});

let killTimer = null;
const wallTimer = setTimeout(() => {
  timedOut = true;
  killedBy = 'SIGTERM';
  child.kill('SIGTERM');
  killTimer = setTimeout(() => {
    killedBy = 'SIGKILL';
    child.kill('SIGKILL');
  }, KILL_AFTER_MS);
}, WALL_LIMIT_MS);

await new Promise((resolve) => {
  child.once('error', (e) => {
    out.spawnError = clean(e.message);
    resolve();
  });
  child.once('close', (code, signal) => {
    marks.close = Math.round(performance.now() - tSpawn);
    out.exitCode = code;
    out.signal = signal;
    resolve();
  });
});
clearTimeout(wallTimer);
if (killTimer) clearTimeout(killTimer);
clearInterval(sampler);
if (pending.trim()) handleLine(pending);

out.timedOut = timedOut;
out.killedBy = killedBy;
out.overflow = overflow;
out.marks = marks;
out.wallLimitMs = WALL_LIMIT_MS;
out.childEnv = childEnvSets;

const lastSamples = [...samples.values()];
out.cpuSeconds = Number((lastSamples.reduce((a, r) => a + r.ticks, 0) / CLK_TCK).toFixed(3));
out.ramPeakBytes = lastSamples.reduce((a, r) => Math.max(a, r.hwm), 0);
out.ramRssMaxBytes = lastSamples.reduce((a, r) => Math.max(a, r.rss), 0);
out.observedProcesses = observed;
const cgroupAfter = readCgroup();
out.cgroup = {
  cpuUsageUsecDelta:
    cgroupBefore.cpuUsageUsec !== null && cgroupAfter.cpuUsageUsec !== null
      ? cgroupAfter.cpuUsageUsec - cgroupBefore.cpuUsageUsec
      : null,
  memoryPeak: cgroupAfter.memoryPeak,
  memoryCurrent: cgroupAfter.memoryCurrent,
};

const init = messages.find((m) => m.type === 'system') ?? null;
out.messageCount = messages.length;
out.messageTypes = [...new Set(messages.map((m) => `${m.type}/${m.subtype}`))];
out.messageKeys = messages.slice(0, 6).map((m) => ({ type: m.type, subtype: m.subtype, keys: m.keys }));

function assistantFacts() {
  const requests = [];
  const toolNames = [];
  const assistantModels = [];
  let toolUse = 0;
  let thinkingBlocks = 0;
  let textBlocks = 0;
  for (const line of clean(stdout).split('\n')) {
    if (!line.trim()) continue;
    let msg;
    try {
      msg = JSON.parse(line);
    } catch {
      continue;
    }
    if (msg?.type !== 'assistant') continue;
    if (typeof msg.message?.model === 'string') assistantModels.push(msg.message.model);
    const blocks = Array.isArray(msg.message?.content) ? msg.message.content : [];
    for (const b of blocks) {
      if (b?.type === 'tool_use') {
        toolUse += 1;
        toolNames.push(typeof b.name === 'string' ? b.name : 'unknown');
      }
      if (b?.type === 'thinking') thinkingBlocks += 1;
      if (b?.type === 'text') textBlocks += 1;
    }
    const u = msg.message?.usage && typeof msg.message.usage === 'object' ? msg.message.usage : {};
    requests.push({
      inputTokens: numberOrNull(u.input_tokens),
      outputTokens: numberOrNull(u.output_tokens),
      cacheReadInputTokens: numberOrNull(u.cache_read_input_tokens),
      cacheCreationInputTokens: numberOrNull(u.cache_creation_input_tokens),
      credits: numberOrNull(u.credits),
      originalCredits: numberOrNull(u.original_credits),
      billable: typeof u.billable === 'boolean' ? u.billable : null,
      requestIdPresent: typeof msg.request_id === 'string',
    });
  }
  return { messageCount: requests.length, toolUse, toolNames, thinkingBlocks, textBlocks, assistantModels, requests };
}
const assistant = assistantFacts();
out.assistant = assistant;

const requestCredits = assistant.requests.map((r) => r.credits).filter((v) => v !== null);
out.requestCredits = {
  values: requestCredits,
  sum: requestCredits.length ? requestCredits.reduce((a, b) => a + b, 0) : null,
  note: 'request-level credits from assistant messages; cross-check only, never added to total_credits',
};

const initLine = (() => {
  let firstSystem = null;
  for (const line of clean(stdout).split('\n')) {
    if (!line.trim()) continue;
    try {
      const msg = JSON.parse(line);
      if (msg?.type !== 'system') continue;
      if (msg.subtype === 'init') return msg;
      if (!firstSystem) firstSystem = msg;
    } catch {}
  }
  return firstSystem;
})();
const str = (v) => (typeof v === 'string' ? clean(v).slice(0, 200) : null);
out.init = initLine
  ? {
      present: true,
      subtype: str(initLine.subtype),
      qodercliVersion: str(initLine.qodercli_version),
      protocolVersion: str(initLine.protocol_version),
      apiKeySource: str(initLine.apiKeySource),
      cwd: str(initLine.cwd),
      model: str(initLine.model),
      permissionMode: str(initLine.permissionMode),
      outputStyle: str(initLine.output_style),
      tools: Array.isArray(initLine.tools) ? initLine.tools.map((t) => str(t)) : null,
      slashCommands: Array.isArray(initLine.slash_commands) ? initLine.slash_commands.length : null,
      agents: Array.isArray(initLine.agents) ? initLine.agents.map((a) => str(a)) : null,
      skills: Array.isArray(initLine.skills) ? initLine.skills.map((s) => str(s)) : null,
      plugins: Array.isArray(initLine.plugins)
        ? initLine.plugins.map((p) => ({ name: str(p?.name), source: str(p?.source) }))
        : null,
      mcpServers: Array.isArray(initLine.mcp_servers)
        ? initLine.mcp_servers.map((s) => ({ name: str(s?.name), status: str(s?.status) }))
        : null,
      capabilities: Array.isArray(initLine.capabilities) ? initLine.capabilities.map((c) => str(c)) : null,
      fastModeState: str(initLine.fast_mode_state),
      sessionIdPresent: typeof initLine.session_id === 'string' && initLine.session_id.length > 0,
      uuidPresent: typeof initLine.uuid === 'string' && initLine.uuid.length > 0,
      keys: Object.keys(initLine).sort(),
    }
  : { present: false };
out.initFound = Boolean(init);

function numberOrNull(v) {
  return typeof v === 'number' && Number.isFinite(v) ? v : null;
}

if (resultMessage) {
  const r = resultMessage;
  const usage = r.usage && typeof r.usage === 'object' ? r.usage : {};
  const modelUsage = r.modelUsage && typeof r.modelUsage === 'object' ? r.modelUsage : {};
  out.result = {
    keys: Object.keys(r).sort(),
    subtype: r.subtype ?? null,
    isError: typeof r.is_error === 'boolean' ? r.is_error : null,
    errorCode: typeof r.error_code === 'number' || typeof r.error_code === 'string' ? r.error_code : null,
    numTurns: numberOrNull(r.num_turns),
    durationMs: numberOrNull(r.duration_ms),
    durationApiMs: numberOrNull(r.duration_api_ms),
    totalCredits: numberOrNull(r.total_credits),
    totalCreditsPresent: 'total_credits' in r,
    totalCostUsdPresent: 'total_cost_usd' in r,
    creditsHistoryIncompletePresent: 'credits_history_incomplete' in r,
    uuidPresent: typeof r.uuid === 'string' && r.uuid.length > 0,
    sessionIdPresent: typeof r.session_id === 'string' && r.session_id.length > 0,
    originKind: typeof r.origin?.kind === 'string' ? r.origin.kind : null,
    permissionDenialCount: Array.isArray(r.permission_denials) ? r.permission_denials.length : null,
    permissionDenials: Array.isArray(r.permission_denials)
      ? r.permission_denials.map((d) => ({ toolName: str(d?.tool_name) }))
      : null,
    resultText: typeof r.result === 'string' ? clean(r.result).slice(0, 500) : null,
    modelUsageKeys: Object.keys(modelUsage).sort(),
    modelUsage: Object.fromEntries(
      Object.entries(modelUsage).map(([k, v]) => [
        k,
        v && typeof v === 'object'
          ? Object.fromEntries(
              Object.entries(v)
                .filter(([, val]) => typeof val === 'number' || typeof val === 'boolean' || typeof val === 'string')
                .map(([kk, val]) => [kk, typeof val === 'string' ? clean(val).slice(0, 120) : val]),
            )
          : null,
      ]),
    ),
    usage: Object.fromEntries(Object.entries(usage).map(([k, v]) => [k, numberOrNull(v)])),
  };
} else {
  out.result = null;
}

out.requestedModel = MODEL;
out.modelUsageKeys = out.result?.modelUsageKeys ?? null;
const usageKeys = out.result?.modelUsageKeys ?? null;
const singleUsageKey = usageKeys && usageKeys.length === 1 ? usageKeys[0] : null;
const initModel = out.init?.model ?? null;
out.modelIdentity = {
  requested: MODEL,
  accepted: ACCEPTED_MODEL_IDENTITY,
  reportedInModelUsage: usageKeys,
  reportedInInit: initModel,
  reportedInAssistant: assistant.assistantModels,
  usageKeyAccepted: singleUsageKey !== null && ACCEPTED_MODEL_IDENTITY.includes(singleUsageKey),
  initModelAccepted: initModel === null ? null : ACCEPTED_MODEL_IDENTITY.includes(initModel),
  matches:
    singleUsageKey !== null &&
    ACCEPTED_MODEL_IDENTITY.includes(singleUsageKey) &&
    (initModel === null || ACCEPTED_MODEL_IDENTITY.includes(initModel)),
};
out.reportedTurns = out.result?.numTurns ?? null;
out.reportedToolCalls = assistant.toolUse;
const mu = out.result?.modelUsage ?? {};
const muKeys = Object.keys(mu);
const sumField = (field) =>
  muKeys.length ? muKeys.reduce((a, k) => a + (numberOrNull(mu[k]?.[field]) ?? 0), 0) : null;
out.tokens = {
  resultUsage: {
    input: out.result?.usage?.input_tokens ?? null,
    output: out.result?.usage?.output_tokens ?? null,
    cacheRead: out.result?.usage?.cache_read_input_tokens ?? null,
    cacheCreation: out.result?.usage?.cache_creation_input_tokens ?? null,
  },
  modelUsage: {
    inputTokens: sumField('inputTokens'),
    outputTokens: sumField('outputTokens'),
    cacheReadInputTokens: sumField('cacheReadInputTokens'),
    cacheCreationInputTokens: sumField('cacheCreationInputTokens'),
    webSearchRequests: sumField('webSearchRequests'),
  },
  requestLevel: assistant.requests,
};
out.credits = {
  reported: out.result?.totalCredits ?? null,
  present: out.result?.totalCreditsPresent ?? false,
  unknown: out.result?.totalCredits === null || out.result?.totalCredits === undefined,
  perModel: muKeys.length ? Object.fromEntries(muKeys.map((k) => [k, numberOrNull(mu[k]?.credits)])) : null,
  requestLevel: requestCredits,
};
out.usd = {
  reportedCostUsdPerModel: muKeys.length ? Object.fromEntries(muKeys.map((k) => [k, numberOrNull(mu[k]?.costUSD)])) : null,
  totalCostUsdPresent: out.result?.totalCostUsdPresent ?? false,
  note: 'credits and USD stay separate units; no conversion is performed; total_cost_usd is undocumented and not used',
};
out.quotaChange = {
  value: null,
  retrievable: false,
  reason:
    'no documented headless quota interface: /usage and /status are TUI-only, and getUsageInfo() needs a Query object whose creation starts an inference; the daemon path is locked',
};

const cleanupStart = performance.now();
let remaining = [];
let payloadPaths = [];
let polls = 0;
while (performance.now() - cleanupStart < CLEANUP_LIMIT_MS) {
  remaining = readProc().filter((r) => /qoder|bun/i.test(r.comm));
  payloadPaths = readdirSync('/tmp').filter((n) => n.startsWith('qoder-sdk-auth-'));
  polls += 1;
  if (remaining.length === 0 && payloadPaths.length === 0) break;
  await new Promise((r) => setTimeout(r, CLEANUP_POLL_MS));
}
out.cleanupMs = Math.round(performance.now() - cleanupStart);
out.cleanupPolls = polls;
out.remainingProcesses = remaining.map((r) => ({ pid: r.pid, comm: r.comm }));
out.authPayloadPaths = payloadPaths.map((n) => `/tmp/${n}`);

function walkFiles(dir, acc = []) {
  let entries = [];
  try {
    entries = readdirSync(dir, { withFileTypes: true });
  } catch {
    return acc;
  }
  for (const entry of entries) {
    const path = `${dir}/${entry.name}`;
    if (entry.isDirectory()) walkFiles(path, acc);
    else if (entry.isFile()) acc.push(path);
  }
  return acc;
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

const configFiles = walkFiles(CONFIG);
const homeFiles = walkFiles(HOME);
const diagFiles = walkFiles(DIAG);
out.post = {
  workdirEntries: readdirSync(WORK),
  configFiles: configFiles.map((p) => ({ path: p, bytes: statSync(p).size })),
  homeFiles: homeFiles.map((p) => ({ path: p, bytes: statSync(p).size })),
  diagFiles: diagFiles.map((p) => ({ path: p, bytes: statSync(p).size })),
  configTree: tree(CONFIG),
  homeTree: tree(HOME),
  diagTree: tree(DIAG),
  sessionRemnants: [...configFiles, ...homeFiles].filter((p) => /\.jsonl$|state\.json$|\/projects\//.test(p)),
  decoyMarkers: ['/tmp/decoy-user-marker', '/tmp/decoy-config-marker'].filter((p) => existsSync(p)),
  tmpEntries: readdirSync('/tmp').sort(),
};

const tokenHits = [];
const promptHits = [];
const decoyHits = [];
const plantedDecoys = new Set(out.decoysPlanted);
for (const path of [...configFiles, ...homeFiles, ...diagFiles]) {
  try {
    if (statSync(path).size > 4 * 1024 * 1024) continue;
    const text = readFileSync(path, 'utf8');
    if (text.includes(token)) tokenHits.push(path);
    if (text.includes(PROMPT)) promptHits.push(path);
    if (text.includes('decoy-server') && !plantedDecoys.has(path)) decoyHits.push(path);
  } catch {}
}
out.post.tokenInDiagnostics = tokenHits;
out.post.promptInDiagnostics = promptHits;
out.post.decoyConfigLoadedIntoDiagnostics = decoyHits;
out.post.diagnosticsEphemeral = true;

function endpointInventory() {
  const runsRoot = `${CONFIG}/logs/runs`;
  const hosts = new Set();
  const requests = [];
  let dirs = [];
  try {
    dirs = readdirSync(runsRoot).sort();
  } catch {
    return { runs: [], hosts: [], requests: [] };
  }
  for (const dir of dirs) {
    const path = `${runsRoot}/${dir}/qodercli.log`;
    try {
      const text = readFileSync(path, 'utf8');
      for (const line of text.split('\n')) {
        const urlMatch = line.match(/url=(https?:\/\/[^\s]+)/);
        if (urlMatch) {
          try {
            const parsed = new URL(urlMatch[1]);
            hosts.add(parsed.host);
          } catch {}
        }
        const req = line.match(/operation=(\S+) method=(\S+) host=(\S+) path=(\S+) status=(\S+)/);
        if (req && requests.length < 80) {
          requests.push({
            operation: req[1],
            method: req[2],
            host: req[3],
            path: req[4].split('?')[0],
            status: req[5],
          });
        }
      }
    } catch {}
  }
  return { runs: dirs, hosts: [...hosts].sort(), requests };
}
out.endpoints = endpointInventory();

out.stdoutBytes = stdout.length;
out.stderrBytes = stderr.length;
out.stdoutHead = clean(stdout).slice(0, 400);
out.stderrHead = clean(stderr).slice(0, 400);
out.tokenInStdout = stdout.includes(token);
out.tokenInStderr = stderr.includes(token);

out.thinking = {
  requested: 'disabled',
  thinkingBlocks: assistant.thinkingBlocks,
};
out.answer = {
  text: out.result?.resultText ?? null,
  matchesExpected:
    typeof out.result?.resultText === 'string'
      ? /^\s*\{\s*"sum"\s*:\s*5\s*\}\s*$/.test(out.result.resultText)
      : null,
};
out.qualification = {
  exitCodeZero: out.exitCode === 0,
  notTimedOut: out.timedOut === false,
  resultSuccess: out.result?.subtype === 'success' && out.result?.isError === false,
  singleTurn: out.result?.numTurns === 1,
  noToolCalls: assistant.toolUse === 0,
  noPermissionDenials: (out.result?.permissionDenialCount ?? 0) === 0,
  initToolsEmpty: Array.isArray(out.init?.tools) && out.init.tools.length === 0,
  initMcpServersEmpty: Array.isArray(out.init?.mcpServers) && out.init.mcpServers.length === 0,
  modelIdentityMatches: out.modelIdentity.matches === true,
  answerMatches: out.answer.matchesExpected === true,
  noLeftoverProcesses: out.remainingProcesses.length === 0,
  noAuthPayload: out.authPayloadPaths.length === 0,
  noSessionRemnants: out.post.sessionRemnants.length === 0,
  workdirClean: out.post.workdirEntries.length === 0,
  noTokenInDiagnostics:
    out.post.tokenInDiagnostics.length === 0 && out.tokenInStdout === false && out.tokenInStderr === false,
  noDecoyTakeover:
    out.post.decoyMarkers.length === 0 && out.post.decoyConfigLoadedIntoDiagnostics.length === 0,
  creditsKnown: out.credits.unknown === false,
};
out.totalMs = Math.round(performance.now() - t0);

console.log(JSON.stringify(out));
