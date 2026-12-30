const ORPHANS = [
  'Mock is disabled for non-serializable types.',
  'Cannot mock never type.',
  'maxMockRecursion',
  'Cannot mock a structural format',
  'Cannot mock a uniqueItems',
];

/** A mock that throws leaves delayed promises nobody can catch. Vitest reports none while this listens. */
export function ignoreOrphanRejections(): void {
  process.on('unhandledRejection', (reason) => {
    if (!(reason instanceof Error && ORPHANS.some((text) => reason.message.includes(text)))) throw reason;
  });
}
