// Pre-forked at plugin load while the host is small: an in-process Rust linter (oxlint) reserves tens of GB
// of address space, after which fork() fails with ENOMEM on Linux. Stays alive across idle/cap daemon evictions
// so lint-worker.ts can respawn daemons without re-forking the host.

import {spawn, type ChildProcess} from 'node:child_process';
import {createInterface} from 'node:readline';
import {SHIM_PREFIX, type ShimCommand, type ShimEvent} from './session-protocol.ts';

let child: ChildProcess | null = null;

process.stdout.on('error', () => {});

function writeControl(payload: ShimEvent): void {
  if (process.stdout.writable) process.stdout.write(JSON.stringify(payload) + '\n');
}

function stopChild(): void {
  if (!child) return;
  const old = child;
  child = null;
  old.stdin?.end();
  old.kill();
}

function startChild(id: number, exec: string, args: string[]): void {
  stopChild();
  const next = spawn(exec, args, {stdio: ['pipe', 'pipe', 'inherit']});
  child = next;
  next.stdin?.on('error', () => {});
  if (next.stdout) {
    createInterface({input: next.stdout}).on('line', (line) => {
      if (child === next && process.stdout.writable) process.stdout.write(line + '\n');
    });
  }
  next.on('error', (error) => {
    console.error(`[mion] spawn-shim could not start ${exec}: ${error.message}`);
    if (child === next) {
      child = null;
      writeControl({__mionShim: 'error', id, message: error.message});
    }
  });
  next.on('exit', (code) => {
    if (child === next) {
      child = null;
      writeControl({__mionShim: 'exit', id, code: code ?? 0});
    }
  });
}

const input = createInterface({input: process.stdin});
input.on('line', (line) => {
  if (line.startsWith(SHIM_PREFIX)) {
    const command = JSON.parse(line) as ShimCommand;
    if (command.__mionShim === 'start') startChild(command.id, command.exec, command.args);
    else if (command.__mionShim === 'stop') stopChild();
    return;
  }
  if (child?.stdin?.writable) child.stdin.write(line + '\n');
});
input.on('close', () => {
  stopChild();
  process.exit(0);
});
