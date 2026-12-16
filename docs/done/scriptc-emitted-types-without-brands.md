---
type: fix
spec: guidelines
size: small
final-size: small
status: done
created: 2026-12-15
---

# scriptc: emitted types carry no format brand or user metadata

## Intent

Types the generator emits for scriptc code drop every format brand (`TF.Email`, `TF.String<{maxLength: 5}>`, ...)
and all user metadata, and keep the base type (`string`, `string[]`, ...). One shared step does it for every
printer, not per format and not per case (owner, 2026-12-15).

Why: scriptc 0.5.1 cannot compile some brands as values. A string format with a tuple parameter (`mockSamples`)
fails with SC2009, scriptc bug 2 `tuple-branded-string-members`. Typed code hits it as soon as the brand reaches a
value position; untyped code (`any`) hides it. Brands are type-level only: the encoder and validator never read them
from the value, so dropping them from the emitted types changes no behaviour.

Record it as a workaround for bug 2 in `ts-go-runtypes/pkg/target/scriptc_workarounds.json` (sites and guide line),
so it is removed when scriptc fixes bug 2.

## Where

- Every printer is a `typeprint.Generator` with `Format` and `Meta` methods (`ts-go-runtypes/pkg/typeprint`).
- The wire printers already drop both: `CloneWireTypeGen` and `CompactWireTypeGen`
  (`cachegen/typefunctions/json_wire_type.go`, `json_compact_wire_type.go`) return no brand from `Format` and the
  base from `Meta`.
- The value-type printers keep them: `dataOnlyGen`, `sourceTypeGen` and `declGen` in `ts-go-runtypes/pkg/convert/`
  call `ctx.formatBrand(n)` and `ctx.metaText(n, base)`.

## Direction

- First list which printer output reaches code that scriptc compiles (generated `T_` aliases, inlined parameter,
  local and return types) and which is user-facing (`.d.ts` declarations, source types users import). User-facing
  types keep their brands: TypeScript checking in the user's own code depends on them. Check this before building.
- Put the stripping in one place every scriptc-facing printer uses (a shared typeprint option, or the shared
  `ctx.formatBrand` / `ctx.metaText` with a strip mode), not a copy in each printer.
- A TS mapped type in the emitted code (`StripMeta<T>`) is an alternative only if a scriptc probe shows it lowers
  statically under `--strict --tier static-only`. A conditional or mapped type scriptc cannot evaluate brings back
  the same problem.
- Test code that types its cases with a brand (`defineSerializationCase<TF.Email>`) uses the same stripped type, so
  no case is skipped for a brand. Probe whether a shared TS helper type works there under strict, or use the base
  type.

## Done when

- A Go test over every format kind and metadata shape shows no scriptc-facing emitted type holds a brand or
  metadata, and user-facing output is unchanged.
- No JS or wire change on Node.
- The workaround is listed for bug 2.

## Shipped

Owner direction (2026-12-16): brand and metadata types stay exactly as on main. Only the printer step ships.

- One `bare` switch on the `T_<id>` printer's context (`NewTypeModulePrinter`): `dataOnlyGen`'s `Format` and `Meta`
  return nothing and the base, and the shared `TF.Formatted*` wrapper step returns the base. The shared walk and the
  wire printers stay as they were.
- The `T_<id>` printer sets it while bug 2 is open (capability `BareTypeModules`, scope `typed`, Node TS emit
  included). `declGen` and `sourceTypeGen` (user-facing `.d.ts`, `mion convert`) keep brands.
- The `as string` casts on typed format reads stay unconditional: a member read (`v.cc[i0]`) does not narrow a union
  arm. Node JS is unchanged.
- Tests: Go over every format family and metadata shape, every kind through the bare printer, bare `T_` modules on a
  Node TS emit, the `as string` cast on both targets, and a nullable format array on the strict lane
  (`features/scriptcStrictFastPath`). Typed `TF.Email` test values still fail scriptc in the test's own code
  (bug 2): that work is its own spec.
