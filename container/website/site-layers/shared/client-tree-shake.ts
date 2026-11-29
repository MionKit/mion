/** The client tree-shake list without `onServerPrefetch`: Vue numbers `useId` ids by it, so the browser needs it too. */
export function keepServerPrefetch(clientComposables: Record<string, string[]>): Record<string, string[]> {
  return { ...clientComposables, vue: (clientComposables.vue ?? []).filter((name) => name !== 'onServerPrefetch') }
}
