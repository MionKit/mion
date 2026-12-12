// scriptc 0.5.1 cannot compile an array, Set or Map intersected with a brand (SC2008), so scriptc drops it
// (branded-collection-intersection).
export type CollectionBrand<_Brand> = unknown;
