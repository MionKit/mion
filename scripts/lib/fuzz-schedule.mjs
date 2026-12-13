// Lanes of one `miondevx core fuzz` run that must not share CPU: contention silently cuts a wall-clock soak's coverage.
export function timeBoxedLanes(lanes, tier, registry, env = process.env) {
  return lanes.filter((lane) =>
    Object.keys(registry[lane].soak ?? {}).some((key) => key.endsWith('_SOAK_MS') && (tier === 'soak' || (!tier && Number(env[key]) > 0)))
  );
}
