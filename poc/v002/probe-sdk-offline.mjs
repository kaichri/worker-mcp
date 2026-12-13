// Offline probe of the documented Qoder SDK surface.
// No network, no login, no provider call: the placeholder token cannot authenticate.
import { mkdirSync, readFileSync, readdirSync, readlinkSync, statSync, writeFileSync } from 'node:fs';
import { setTimeout as sleep } from 'node:timers/promises';

const SDK = '/opt/node_modules/@qoder-ai/qoder-agent-sdk/dist/index.js';
const PLACEHOLDER = 'offline-placeholder-not-a-token';
const HOME = '/tmp/sdk-home';
const CONFIG = '/tmp/sdk-config';
const WORK = '/tmp/sdk-work';
const MODEL = 'qfmodel';

const scrub = (v) => String(v).split(PLACEHOLDER).join('[REDACTED]');
const kv = (k, v) => console.log(`${k}=${scrub(v)}`);

const TRACKED_ENV = [
  'HOME',
  'QODER_AGENT_SDK_DAEMON',
  'QODER_AGENT_SDK_ENTRYPOINT',
  'QODER_AGENT_SDK_VERSION',
  'QODER_CONFIG_DIR',
  'QODER_MODEL',
  'QODER_PERMISSION_MODE',
  'QODER_SDK_AUTH_PAYLOAD_FILE',
  'QODER_SUBAGENT_MODEL',
  'QODER_WORKING_DIR',
];

for (const dir of [HOME, CONFIG, WORK]) mkdirSync(dir, { recursive: true });

const observed = new Map();
const canUseToolCalls = [];

function recordProcess(pid) {
  try {
    const status = readFileSync(`/proc/${pid}/status`, 'utf8');
    const argv = readFileSync(`/proc/${pid}/cmdline`, 'utf8').split('\0').filter(Boolean);
    let envNames = [];
    let envHasToken = false;
    const envValues = {};
    let payload = { path: 'absent', exists: false, mode: 'n/a', bytes: 'n/a', containsToken: 'n/a' };
    try {
      const environ = readFileSync(`/proc/${pid}/environ`, 'utf8').split('\0').filter(Boolean);
      envNames = environ.map((e) => e.split('=')[0]).sort();
      envHasToken = environ.some((e) => e.includes(PLACEHOLDER));
      for (const entry of environ) {
        const idx = entry.indexOf('=');
        const name = entry.slice(0, idx);
        if (TRACKED_ENV.includes(name)) envValues[name] = entry.slice(idx + 1);
      }
      const payloadPath = envValues.QODER_SDK_AUTH_PAYLOAD_FILE;
      if (payloadPath) {
        payload.path = payloadPath;
        try {
          const st = statSync(payloadPath);
          payload.exists = true;
          payload.mode = (st.mode & 0o777).toString(8);
          payload.bytes = st.size;
          payload.containsToken = readFileSync(payloadPath, 'utf8').includes(PLACEHOLDER);
        } catch {
          payload.exists = false;
        }
      }
    } catch {}
    let cwd = 'unreadable';
    try {
      cwd = readlinkSync(`/proc/${pid}/cwd`);
    } catch {}
    const record = {
      pid: Number(pid),
      ppid: Number((status.match(/^PPid:\s+(\d+)/m) || [])[1]),
      exe: argv[0] ?? '',
      argc: argv.length,
      argvTail: argv.slice(1).join(' '),
      envNames,
      envValues,
      payload,
      cwd,
      argvHasToken: argv.some((a) => a.includes(PLACEHOLDER)),
      envHasToken,
    };
    if (!observed.has(record.pid)) observed.set(record.pid, record);
  } catch {}
}

function scanChildren() {
  for (const entry of readdirSync('/proc')) {
    if (!/^\d+$/.test(entry)) continue;
    try {
      const status = readFileSync(`/proc/${entry}/status`, 'utf8');
      const ppid = Number((status.match(/^PPid:\s+(\d+)/m) || [])[1]);
      if (ppid === process.pid) recordProcess(entry);
    } catch {}
  }
}

function scanRuntimeProcesses() {
  const out = [];
  for (const entry of readdirSync('/proc')) {
    if (!/^\d+$/.test(entry)) continue;
    try {
      const status = readFileSync(`/proc/${entry}/status`, 'utf8');
      const comm = (status.match(/^Name:\s+(.+)$/m) || [])[1] ?? '';
      if (!/qoder|node|bun/i.test(comm)) continue;
      const ppid = Number((status.match(/^PPid:\s+(\d+)/m) || [])[1]);
      if (Number(entry) === process.pid) continue;
      out.push({ pid: Number(entry), ppid, comm });
    } catch {}
  }
  return out;
}

const scanner = setInterval(scanChildren, 50);

function payloadState() {
  const path = [...observed.values()].map((r) => r.payload?.path).find((p) => p && p !== 'absent');
  if (!path) return 'none';
  try {
    const st = statSync(path);
    return `present ${path} mode=${(st.mode & 0o777).toString(8)} bytes=${st.size}`;
  } catch {
    return `absent ${path}`;
  }
}

const sdk = await import(SDK);

// 1. resolveSettings: documented, does not start qodercli.
writeFileSync(`${CONFIG}/settings.json`, readFileSync('/opt/v002/settings.pinned.json', 'utf8'));
mkdirSync(`${HOME}/.qoder`, { recursive: true });
writeFileSync(
  `${HOME}/.qoder/settings.json`,
  JSON.stringify({ general: { enableAutoUpdate: true }, probeMarker: 'home-layer' }),
);
process.env.QODER_CONFIG_DIR = CONFIG;

let t = Date.now();
const userLayer = await sdk.resolveSettings({ cwd: WORK, settingSources: ['user'] });
kv('resolve_user_ms', Date.now() - t);
kv('resolve_user_sources', JSON.stringify((userLayer.sources ?? []).map((s) => ({ source: s.source, path: s.path }))));
kv('resolve_user_keys', Object.keys(userLayer.effective ?? {}).sort().join(','));
kv('resolve_user_enableAutoUpdate', String(userLayer.effective?.general?.enableAutoUpdate));
kv('resolve_user_privacy', String(userLayer.effective?.privacy?.usageStatisticsEnabled));

t = Date.now();
const noLayer = await sdk.resolveSettings({ cwd: WORK, settingSources: [] });
kv('resolve_none_ms', Date.now() - t);
kv('resolve_none_keys', Object.keys(noLayer.effective ?? {}).sort().join(','));

const childEnv = {
  PATH: '/usr/local/bin:/usr/bin:/bin',
  HOME,
  XDG_CONFIG_HOME: `${HOME}/config`,
  XDG_CACHE_HOME: `${HOME}/cache`,
  XDG_STATE_HOME: `${HOME}/state`,
  LANG: 'C.UTF-8',
  QODER_CONFIG_DIR: CONFIG,
  QODER_WORKING_DIR: WORK,
  QODER_MODEL: MODEL,
  QODER_SUBAGENT_MODEL: MODEL,
  QODER_PERMISSION_MODE: 'dont_ask',
  QODER_PROGRAM_STATUS: '0',
  QODER_FEATURE_WORKFLOWS_DISABLE: '1',
};

const denyAll = async (toolName) => {
  canUseToolCalls.push(String(toolName));
  return { behavior: 'deny', message: 'worker-mcp probe denies every tool', interrupt: true };
};

const baseOptions = () => ({
  auth: sdk.accessToken(PLACEHOLDER),
  cwd: WORK,
  pathToQoderCLIExecutable: '/opt/qodercli',
  env: childEnv,
  model: MODEL,
  tools: [],
  disallowedTools: ['*'],
  settingSources: [],
  settings: '/opt/v002/settings.pinned.json',
  strictMcpConfig: true,
  mcpServers: {},
  skills: [],
  plugins: [],
  hooks: {},
  agents: {},
  persistSession: false,
  maxTurns: 1,
});

const summarize = (r) => {
  if (r === null || r === undefined) return String(r);
  if (Array.isArray(r)) return `array(${r.length})${r.length ? ` keys=${Object.keys(r[0] ?? {}).sort().join('|')}` : ''}`;
  if (typeof r === 'object') return `object keys=${Object.keys(r).sort().join('|')}`;
  return typeof r;
};

const METHODS = [
  'initializationResult',
  'accountInfo',
  'getAvailableModels',
  'getUsageInfo',
  'getContextUsage',
  'supportedCommands',
  'mcpServerStatus',
];

async function attempt(label, extraOptions) {
  const abort = new AbortController();
  const options = { ...baseOptions(), ...extraOptions, abortController: abort };
  const t0 = Date.now();
  let q;
  try {
    q = sdk.query({ prompt: 'ping', options });
    kv(`${label}_ctor`, 'ok');
  } catch (e) {
    kv(`${label}_ctor`, `error ${e?.constructor?.name}: ${e?.message}`);
    return;
  }

  const kinds = [];
  let iterError = null;
  const deadline = setTimeout(() => abort.abort(), 45000);
  try {
    for await (const m of q) {
      kinds.push(`${m.type}${m.subtype ? `:${m.subtype}` : ''}@${Date.now() - t0}ms`);
      if (m.type === 'system' && m.subtype === 'init') {
        kv(`${label}_init_model`, m.model);
        kv(`${label}_init_tools`, JSON.stringify(m.tools));
        kv(`${label}_init_mcp_servers`, JSON.stringify(m.mcp_servers));
        kv(`${label}_init_permissionMode`, m.permissionMode);
        kv(`${label}_init_skills`, JSON.stringify(m.skills));
        kv(`${label}_init_plugins`, JSON.stringify(m.plugins));
        kv(`${label}_init_agents`, JSON.stringify(m.agents ?? []));
        kv(`${label}_init_cwd`, m.cwd);
        kv(`${label}_init_cli_version`, m.qodercli_version);
        kv(`${label}_init_protocol_version`, m.protocol_version ?? 'absent');
        kv(`${label}_init_apiKeySource`, m.apiKeySource);
      }
    }
  } catch (e) {
    iterError = e;
  }
  clearTimeout(deadline);
  kv(`${label}_messages`, kinds.join(','));
  kv(`${label}_iter_ms`, Date.now() - t0);
  kv(`${label}_iter_error`, iterError ? `${iterError?.constructor?.name}: ${iterError?.message}` : 'none');

  for (const name of METHODS) {
    if (typeof q?.[name] !== 'function') {
      kv(`${label}_method_${name}`, 'absent');
      continue;
    }
    const tMethod = Date.now();
    try {
      const result = await Promise.race([
        q[name](),
        sleep(15000).then(() => {
          throw new Error('timeout');
        }),
      ]);
      kv(`${label}_method_${name}`, `ok ${Date.now() - tMethod}ms ${summarize(result)}`);
    } catch (e) {
      kv(`${label}_method_${name}`, `error ${Date.now() - tMethod}ms ${e?.constructor?.name}: ${e?.message}`);
    }
  }

  kv(`${label}_has_close`, String(typeof q?.close === 'function'));
  try {
    await q?.close?.();
    kv(`${label}_close`, 'ok');
  } catch (e) {
    kv(`${label}_close`, `error ${e?.constructor?.name}: ${e?.message}`);
  }

  await sleep(3000);
  kv(`${label}_runtime_processes_after_close`, JSON.stringify(scanRuntimeProcesses()));
  kv(`${label}_auth_payload_after_close`, payloadState());
}

await attempt('dontAsk', { permissionMode: 'dontAsk' });
await attempt('default', { permissionMode: 'default', canUseTool: denyAll });
await attempt('default2', { permissionMode: 'default', canUseTool: denyAll });

// 3. startup(): documented warm start.
const tStartup = Date.now();
try {
  const warm = await sdk.startup({
    options: { ...baseOptions(), permissionMode: 'default', canUseTool: denyAll },
    initializeTimeoutMs: 20000,
  });
  kv('startup', `ok ${Date.now() - tStartup}ms`);
  warm.close();
  kv('startup_close', 'ok');
} catch (e) {
  kv('startup', `error ${Date.now() - tStartup}ms ${e?.constructor?.name}: ${e?.message}`);
}
await sleep(3000);

clearInterval(scanner);
scanChildren();

const records = [...observed.values()];
kv('observed_child_count', records.length);
kv('observed_exes', [...new Set(records.map((r) => r.exe.split('/').pop()))].join(','));
kv('observed_argc', [...new Set(records.map((r) => String(r.argc)))].join(','));
kv('observed_argv_tail', [...new Set(records.map((r) => r.argvTail))].join(' | '));
kv('observed_cwd', [...new Set(records.map((r) => r.cwd))].join(' | '));
kv('observed_env_name_sets', [...new Set(records.map((r) => r.envNames.join(',')))].join(' | '));
kv('observed_env_values', JSON.stringify(records.map((r) => r.envValues)));
kv('observed_payload', JSON.stringify(records.map((r) => r.payload)));
kv('observed_argv_has_token', String(records.some((r) => r.argvHasToken)));
kv('observed_env_has_token', String(records.some((r) => r.envHasToken)));
kv('canUseTool_calls', JSON.stringify(canUseToolCalls));

// 4. Termination behaviour of the process-wide daemon after the documented close().
kv('daemon_before_terminate', JSON.stringify(scanRuntimeProcesses()));
for (const p of scanRuntimeProcesses()) {
  if (p.comm !== 'qodercli') continue;
  try {
    process.kill(p.pid, 'SIGTERM');
    kv(`sigterm_${p.pid}`, 'sent');
  } catch (e) {
    kv(`sigterm_${p.pid}`, `error ${e?.constructor?.name}: ${e?.message}`);
  }
}
await sleep(10000);
kv('daemon_after_sigterm', JSON.stringify(scanRuntimeProcesses()));
for (const p of scanRuntimeProcesses()) {
  if (p.comm !== 'qodercli') continue;
  try {
    process.kill(p.pid, 'SIGKILL');
    kv(`sigkill_${p.pid}`, 'sent');
  } catch (e) {
    kv(`sigkill_${p.pid}`, `error ${e?.constructor?.name}: ${e?.message}`);
  }
}
await sleep(2000);
kv('daemon_after_sigkill', JSON.stringify(scanRuntimeProcesses()));

kv('tmp_entries_at_end', readdirSync('/tmp').sort().join(','));
kv('auth_payload_file_at_end', payloadState());

console.log('PROBE_DONE');
