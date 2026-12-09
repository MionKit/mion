// Worker half of the lint session's sync bridge (session.ts): async resolver work behind the rule thread's Atomics.wait.
// One resolver connection per run amortises the tsgo Program; spawn-shim.ts is pre-spawned at plugin load, while the
// host is still small enough to fork, and stays alive to respawn daemons evicted by MION_DAEMON_IDLE_MS or
// MION_MAX_DAEMONS. Per file, like the unplugin's HMR pivot: setSources with the buffer text, then one scanFiles
// with checkRouterRules + includeRtDiagnostics returns the build's report plus the lint-only route rules.

import {spawn, type ChildProcess} from 'node:child_process';
import {existsSync} from 'node:fs';
import path from 'node:path';
import {createInterface} from 'node:readline';
import {PassThrough} from 'node:stream';
import {fileURLToPath} from 'node:url';
import {BroadcastChannel, parentPort, threadId, workerData} from 'node:worker_threads';
import {getExePath} from '@mionjs/bin-compiler';
import {Family, Level, Severity, type Capabilities, type Diagnostic} from '../core/protocol.ts';
import {
  buildResolverArgs,
  readDaemonIdleMs,
  readMaxDaemons,
  ResolverClient,
  ResolverStreamClient,
  type ResolverConnection,
} from '../core/resolver-client.ts';
import {
  LINT_DAEMON_CHANNEL,
  LINT_RESOLVER_OPTIONS,
  WAKE_INDEX,
  type LintDaemonPoolMessage,
  type LintWorkerCapabilitiesRequest,
  type LintWorkerData,
  type LintWorkerRequest,
  type LintWorkerResponse,
} from './session-protocol.ts';
import {anchoredIn} from './diagnosticRouting.ts';
import {vueLintSource} from './vueSfc.ts';

const SHIM_PREFIX = '{"__mionShim":';

type ShimEvent =
  | {__mionShim: 'started'; pid?: number}
  | {__mionShim: 'exit'; code: number}
  | {__mionShim: 'error'; message: string};

const data = workerData as LintWorkerData;
const requests = data.port;
const signal = data.signal;

let connection: ResolverConnection | null = null;
let activeStream: ResolverStreamClient | null = null;
let activeStdout: PassThrough | null = null;
let capabilitiesSent = false;
let busy = false;
let lastUsed = 0;
let idleTimer: NodeJS.Timeout | null = null;

// Cross-worker LRU state keyed by worker threadId so MION_MAX_DAEMONS bounds all lint workers in the process.
const peers = new Map<number, {ts: number; idle: boolean}>();
const poolChannel = new BroadcastChannel(LINT_DAEMON_CHANNEL);
poolChannel.unref();

function nowMs(): number {
  return performance.timeOrigin + performance.now();
}

function clearIdleTimer(): void {
  if (!idleTimer) return;
  clearTimeout(idleTimer);
  idleTimer = null;
}

function clearConnectionState(): void {
  clearIdleTimer();
  connection = null;
  activeStream = null;
  activeStdout = null;
  if (peers.delete(threadId)) poolChannel.postMessage({type: 'closed', id: threadId} satisfies LintDaemonPoolMessage);
}

function closeConnection(): void {
  const old = connection;
  clearConnectionState();
  old?.close();
}

function evictConnection(): void {
  if (!connection || busy) return;
  closeConnection();
}

function broadcastState(idle: boolean): void {
  lastUsed = nowMs();
  peers.set(threadId, {ts: lastUsed, idle});
  poolChannel.postMessage({type: 'state', id: threadId, ts: lastUsed, idle} satisfies LintDaemonPoolMessage);
}

function evictIfOverCap(): void {
  if (!connection || busy) return;
  const cap = readMaxDaemons();
  if (cap === 0 || peers.size <= cap) return;
  const idleIds = [...peers.entries()]
    .filter(([, entry]) => entry.idle)
    .sort((a, b) => a[1].ts - b[1].ts || a[0] - b[0])
    .map(([id]) => id);
  const overflow = peers.size - cap;
  if (idleIds.slice(0, overflow).includes(threadId)) evictConnection();
}

function scheduleIdleTimer(): void {
  clearIdleTimer();
  if (!connection || busy) return;
  const idleMs = readDaemonIdleMs();
  if (idleMs === 0) return;
  idleTimer = setTimeout(() => {
    idleTimer = null;
    evictConnection();
  }, idleMs);
  idleTimer.unref?.();
}

poolChannel.onmessage = (event) => {
  const message = event.data as LintDaemonPoolMessage;
  if (message.type === 'hello') {
    if (connection) {
      poolChannel.postMessage({type: 'state', id: threadId, ts: lastUsed, idle: !busy} satisfies LintDaemonPoolMessage);
    }
    return;
  }
  if (message.type === 'closed') {
    peers.delete(message.id);
    return;
  }
  if (message.type === 'state') {
    peers.set(message.id, {ts: message.ts, idle: message.idle});
    evictIfOverCap();
  }
};
poolChannel.postMessage({type: 'hello', id: threadId} satisfies LintDaemonPoolMessage);

// Pre-spawn the supervisor NOW, while forking is still possible; the session awaits the shimReady signal below
// before the plugin finishes loading. On failure (or opt-out) the direct spawn path serves small hosts.
let shim: ChildProcess | null = null;
if (process.env.MION_LINT_PRESPAWN !== '0') {
  try {
    const launcher = spawn(process.execPath, [fileURLToPath(new URL('./spawn-shim.js', import.meta.url))], {
      stdio: ['pipe', 'pipe', 'inherit'],
    });
    shim = launcher;
    launcher.stdin?.on('error', () => {});
    if (launcher.stdout) {
      createInterface({input: launcher.stdout}).on('line', (line) => {
        if (line.startsWith(SHIM_PREFIX)) {
          const event = JSON.parse(line) as ShimEvent;
          if (event.__mionShim === 'exit') {
            const stream = activeStream;
            clearConnectionState();
            stream?.markClosed('resolver exited');
          } else if (event.__mionShim === 'error') {
            const stream = activeStream;
            clearConnectionState();
            stream?.markClosed(`spawn failed: ${event.message}`);
          }
          return;
        }
        activeStdout?.write(line + '\n');
      });
    }
    launcher.on('error', () => {
      const stream = activeStream;
      if (shim === launcher) shim = null;
      clearConnectionState();
      stream?.markClosed('spawn failed');
    });
    launcher.on('exit', () => {
      const stream = activeStream;
      if (shim === launcher) shim = null;
      clearConnectionState();
      stream?.markClosed('resolver exited');
    });
    // Unref the child AND its pipes (net.Sockets at runtime) or an idle shim keeps the worker's loop alive.
    launcher.unref();
    (launcher.stdin as unknown as {unref?: () => void}).unref?.();
    (launcher.stdout as unknown as {unref?: () => void}).unref?.();
  } catch {
    shim = null;
  }
}
parentPort?.postMessage({shimReady: true});

// resolveConfiguredBinary checks the path up front so a typo reports as a config mistake naming the setting, not
// an opaque spawn failure. Never falls back to another binary, whose version would key caches differently.
function resolveConfiguredBinary(binary: string): string {
  const resolved = path.resolve(binary);
  if (!existsSync(resolved)) {
    throw new Error(`settings.mion.binary=${binary} does not exist (resolved to ${resolved})`);
  }
  return resolved;
}

// The connection is long-lived, so the first request's tsconfig and binary fix the options for every later file.
async function ensureConnection(tsconfig: string, binary: string): Promise<ResolverConnection> {
  if (connection) {
    broadcastState(false);
    return connection;
  }
  capabilitiesSent = false;
  // getExePath honours MION_BIN.
  // An unset tsconfig is discovered as tsc does, with its FULL options, so lint type-checks like the build.
  // Single-threaded: one file at a time, and a light child keeps editor/CI hosts under process and memory limits.
  const binaryPath = binary ? resolveConfiguredBinary(binary) : getExePath();
  const args = buildResolverArgs(process.cwd(), tsconfig, LINT_RESOLVER_OPTIONS);
  if (shim?.stdin && shim.stdout && shim.exitCode === null) {
    const launcher = shim;
    const launcherStdin = shim.stdin;
    const stdout = new PassThrough();
    activeStdout = stdout;
    launcherStdin.write(JSON.stringify({__mionShim: 'start', exec: binaryPath, args}) + '\n');
    const stream = new ResolverStreamClient(launcherStdin, stdout, () => {
      if (activeStdout === stdout) activeStdout = null;
      stdout.end();
      if (launcherStdin.writable && launcher.exitCode === null) {
        launcherStdin.write(JSON.stringify({__mionShim: 'stop'}) + '\n');
      }
    });
    activeStream = stream;
    connection = stream;
    broadcastState(false);
    return connection;
  }
  connection = new ResolverClient(binaryPath, process.cwd(), tsconfig, LINT_RESOLVER_OPTIONS);
  broadcastState(false);
  return connection;
}

// The transport's own connection-death strings, not a per-file op error the resolver answered with.
const connectionLostPattern = /resolver exited|spawn failed|resolver is closed/;

async function lintOne(request: LintWorkerRequest): Promise<LintWorkerResponse> {
  busy = true;
  clearIdleTimer();
  try {
    // Retry once to recover transient failures; the fallback can also fail.
    for (let attempt = 0; ; attempt++) {
      let stage: 'connect' | 'scan' = 'connect';
      let scanned = request.file;
      try {
        const resolver = await ensureConnection(request.tsconfig ?? '', request.binary ?? '');
        stage = 'scan';
        const vue = request.file.endsWith('.vue') ? vueLintSource(request.file, request.text) : undefined;
        scanned = vue?.virtualFile ?? request.file;
        const rel = path.relative(process.cwd(), scanned) || scanned;
        await resolver.setSources({[rel]: vue?.text ?? request.text});
        const capabilities = await resolver.capabilities();
        const ext = Object.fromEntries(capabilities.scanChecks.map((check) => [check.name, true]));
        const result = await resolver.scanFiles([rel], {
          checkRouterRules: true,
          includeRtDiagnostics: true,
          ext,
        });
        // The resolver runs the JS engine for format-* verdicts; the worker must not recheck them.
        let diagnostics = (result.diagnostics ?? []) as Diagnostic[];
        if (vue)
          diagnostics = diagnostics.flatMap((diagnostic) =>
            anchoredIn(diagnostic, scanned) ? (vue.toVue(diagnostic) ?? []) : [diagnostic]
          );
        return {seq: request.seq, diagnostics, downgradeErrors: result.downgradeErrors, ...firstCapabilities(capabilities)};
      } catch (error) {
        const message = error instanceof Error ? error.message : String(error);
        // The import gate can admit JavaScript excluded by allowJs.
        if (stage === 'scan' && message.includes('source file not in program:')) {
          return /\.(?:[cm]?js|jsx)$/i.test(scanned) ? {seq: request.seq, diagnostics: []} : {seq: request.seq, error: message};
        }
        // Config failures are deterministic, so keep the connection: setSources reparses the config on the next lint.
        if (message.includes('config-tsconfig-not-loaded')) {
          return {
            seq: request.seq,
            diagnostics: [
              {
                code: 'config-tsconfig-not-loaded',
                family: Family.Marker,
                severity: Severity.Error,
                level: Level.Error,
                args: [message.replace(/^.*config-tsconfig-not-loaded\s*/, '')],
                site: {filePath: request.file, startLine: 1, startCol: 1},
              },
            ],
          };
        }
        closeConnection();
        if (attempt === 0) {
          await new Promise((resolve) => setTimeout(resolve, 250));
          continue;
        }
        return {seq: request.seq, error: message, fatal: stage === 'connect' || connectionLostPattern.test(message)};
      }
    }
  } finally {
    busy = false;
    if (connection) {
      broadcastState(true);
      evictIfOverCap();
      if (connection) scheduleIdleTimer();
    }
  }
}

// The capabilities ride only the first response of a connection: the rule thread registers them once.
function firstCapabilities(capabilities: Capabilities): {capabilities?: Capabilities} {
  if (capabilitiesSent) return {};
  capabilitiesSent = true;
  return {capabilities};
}

async function answerCapabilities(request: LintWorkerCapabilitiesRequest): Promise<LintWorkerResponse> {
  busy = true;
  clearIdleTimer();
  try {
    const resolver = await ensureConnection(request.tsconfig ?? '', request.binary ?? '');
    const capabilities = await resolver.capabilities();
    capabilitiesSent = true;
    return {seq: request.seq, capabilities};
  } catch (error) {
    const message = error instanceof Error ? error.message : String(error);
    closeConnection();
    return {seq: request.seq, error: message, fatal: true};
  } finally {
    busy = false;
    if (connection) {
      broadcastState(true);
      evictIfOverCap();
      if (connection) scheduleIdleTimer();
    }
  }
}

requests.on('message', (request: LintWorkerRequest | LintWorkerCapabilitiesRequest) => {
  const answer = 'capabilities' in request ? answerCapabilities(request) : lintOne(request);
  void answer.then((response) => {
    requests.postMessage(response);
    // Wake the rule thread AFTER the response is queued on the port.
    Atomics.store(signal, WAKE_INDEX, response.seq);
    Atomics.notify(signal, WAKE_INDEX);
  });
});

// Close the child so the Go process exits promptly.
parentPort?.on('message', (message: {close?: boolean}) => {
  if (message?.close) {
    closeConnection();
    shim?.kill();
    shim = null;
    poolChannel.close();
    process.exit(0);
  }
});
