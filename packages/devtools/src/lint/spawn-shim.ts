// The lint session's early fork, started at PLUGIN LOAD while the host process is still small: a host that
// runs the Rust linter in-process (oxlint) reserves tens of GB of address space once linting starts, after
// which fork() fails with ENOMEM on Linux, so the resolver can never be spawned lazily. This supervisor stays
// alive across daemon idle/cap evictions and accepts FIFO newline-delimited control commands on stdin:
// `{"__mionShim":"start","exec":"...","args":[...]}` and `{"__mionShim":"stop"}`. All other lines forward to
// the active child's stdin, and only the active child's stdout lines forward back to the worker.

import {spawn, type ChildProcess} from 'node:child_process';
import {createInterface} from 'node:readline';

const SHIM_PREFIX = '{"__mionShim":';

type ShimCommand = {__mionShim: 'start'; exec: string; args: string[]} | {__mionShim: 'stop'};

let child: ChildProcess | null = null;

process.stdout.on('error', () => {});

function writeControl(payload: Record<string, unknown>): void {
  if (process.stdout.writable) process.stdout.write(JSON.stringify(payload) + '\n');
}

function stopChild(): void {
  if (!child) return;
  const old = child;
  child = null;
  old.stdin?.end();
  old.kill();
}

function startChild(exec: string, args: string[]): void {
  stopChild();
  const next = spawn(exec, args, {stdio: ['pipe', 'pipe', 'inherit']});
  child = next;
  next.stdin?.on('error', () => {});
  writeControl({__mionShim: 'started', pid: next.pid});
  if (next.stdout) {
    createInterface({input: next.stdout}).on('line', (line) => {
      if (child === next && process.stdout.writable) process.stdout.write(line + '\n');
    });
  }
  next.on('error', (error) => {
    console.error(`[mion] spawn-shim could not start ${exec}: ${error.message}`);
    if (child === next) {
      child = null;
      writeControl({__mionShim: 'error', message: error.message});
    }
  });
  next.on('exit', (code) => {
    if (child === next) {
      child = null;
      writeControl({__mionShim: 'exit', code: code ?? 0});
    }
  });
}

const input = createInterface({input: process.stdin});
input.on('line', (line) => {
  if (line.startsWith(SHIM_PREFIX)) {
    const command = JSON.parse(line) as ShimCommand;
    if (command.__mionShim === 'start') startChild(command.exec, command.args);
    else if (command.__mionShim === 'stop') stopChild();
    return;
  }
  if (child?.stdin?.writable) child.stdin.write(line + '\n');
});
input.on('close', () => {
  stopChild();
  process.exit(0);
});
