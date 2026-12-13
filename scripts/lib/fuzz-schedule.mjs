// The lanes of a multi-lane `miondevx core fuzz` run that must not share CPU: contention silently cuts a wall
// clock's coverage. A lane is time-boxed when its budget is a MION_FUZZ_*_SOAK_MS clock: `--soak`, or a soak var
// exported by hand with no tier. Count runs are immune.
export function timeBoxedLanes(lanes, tier, registry, env = process.env) {
  return lanes.filter((lane) =>
    Object.keys(registry[lane].soak ?? {}).some((key) => key.endsWith('_SOAK_MS') && (tier === 'soak' || (!tier && Number(env[key]) > 0)))
  );
}
