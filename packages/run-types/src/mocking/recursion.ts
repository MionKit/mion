// Which types loop: the mock counts their visits against `maxMockRecursion`.
// Twin of `MockLoopIDs` (ts-go-runtypes/pkg/reflection/mock_loops.go), which generated mocks go by.

import type {RunType} from '../runtypes/types.ts';

const recursiveNodes = new WeakMap<RunType, boolean>();

/** True when a mock of `target` can reach `target` again. **/
export function isRecursive(target: RunType): boolean {
  const known = recursiveNodes.get(target);
  if (known !== undefined) return known;
  const seen = new Set<RunType>();
  const pending = mockedParts(target);
  let found = false;
  while (pending.length > 0 && !found) {
    const node = pending.pop() as RunType;
    if (node === target) found = true;
    if (seen.has(node)) continue;
    seen.add(node);
    pending.push(...mockedParts(node));
  }
  recursiveNodes.set(target, found);
  return found;
}

/** A signature keeps its nodes in slots not read here, so a method is no way in. **/
function mockedParts(node: RunType): RunType[] {
  const parts: RunType[] = [];
  const add = (part: RunType | undefined): void => {
    if (part && !part.isStatic) parts.push(part);
  };
  add(node.child);
  for (const child of node.children ?? []) add(child);
  for (const argument of node.arguments ?? []) add(argument);
  for (const name of node.propNames ?? []) add(name);
  for (const entry of node.contains ?? []) add(entry.child);
  for (const entry of node.patternProps ?? []) add(entry.value);
  return parts;
}
