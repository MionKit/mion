// scriptc 0.6.1 cannot compile a brand on an array, Set or Map: SC2008 (branded-collection-intersection).
export type CollectionBrand<_Brand> = unknown;
