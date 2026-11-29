/** Vue numbers `useId` ids by `onServerPrefetch`, so the browser bundle must keep it too. */
export function keepServerPrefetch(clientComposables: Record<string, string[]>): Record<string, string[]> {
  return { ...clientComposables, vue: (clientComposables.vue ?? []).filter((name) => name !== 'onServerPrefetch') }
}
