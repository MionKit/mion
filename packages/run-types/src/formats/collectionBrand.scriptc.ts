// scriptc 0.5.1 cannot compile an array, Set or Map intersected with a brand (SC2008), so under scriptc the brand is dropped.
export type CollectionBrand<_Brand> = unknown;
