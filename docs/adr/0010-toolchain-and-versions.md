# ADR 0010: Toolchain and package versions

**Status:** Accepted (Wave 0A). The versions below are what the tests in this commit actually ran against on darwin/arm64.

## Decision

### Toolchain (`mise.toml`)

| Tool | Version | Notes |
| - | - | - |
| Go | 1.27.4 | Module `symbios`. |
| Node.js | 26.14.0 | Runs `.ts` directly through built-in type stripping (as `apps/web/scripts/smoke-check.ts`). There is no build step and no `dist/`. |
| pnpm | 12.27.0 | Workspaces `apps/*` and `packages/*`. `packageManager` pins it. Use pnpm for this repo, not npm, yarn or bun. |
| PostgreSQL | 18.7 | Local store tests. Compose and CI reference the `postgres:18.7` image, which has not been pulled yet because the Docker daemon was unavailable. |

### Go modules (`go.mod`)

| Module | Version | Use |
| - | - | - |
| `github.com/santhosh-tekuri/jsonschema/v6` | v6.0.3 | Runtime validation of every contract, against the embedded schemas. |
| `github.com/jackc/pgx/v5` | v5.13.0 | Postgres driver and pool (indirect: puddle v2.2.3, x/text v0.44.0, x/sync v0.25.0). |
| `github.com/openai/openai-go/v4` | v4.15.0 | The mind only, behind `internal/mind/models/openai.go` (indirect: tidwall gjson, sjson, match, pretty). |
| stdlib `encoding/json/v2`, `encoding/json/jsontext` | Go 1.27 | Generated (un)marshalers, `omitzero`, `RejectUnknownMembers`. **Go 1.27 still gates this package behind the `jsonv2` experiment, enabled by default.** `GOEXPERIMENT=nojsonv2` breaks the build. If the API changes before it graduates, the fix is confined to the generator templates and `internal/world/state.go`. |

### JS packages (`pnpm-lock.yaml`)

| Package | Version | Where |
| - | - | - |
| `typescript` | 7.0.2 | Every package (`tsc` is the native TS 7 compiler). |
| `vitest` | 5.1.2 | Every package (Vite 8.4.1 is pulled in transitively). |
| `@types/node` | 26.6.11 | Every package. |
| `ajv` | 8.20.0 | `@symbios/contracts` validator (Ajv2020). |

### TypeScript settings (`tsconfig.base.json`)

- `strict`, `noUncheckedIndexedAccess`, `exactOptionalPropertyTypes`, `verbatimModuleSyntax`, `isolatedModules`, `noEmit`.
- `erasableSyntaxOnly`, `allowImportingTsExtensions` and `rewriteRelativeImportExtensions`, with relative imports written as `.ts`. Every source file runs unchanged under Node type stripping, so enums and parameter properties are not allowed.
- Packages export TS sources (`exports: { ".": "./src/index.ts" }`). Workspace consumers import them directly.

### Other choices

- **Float scalars are type aliases.** In generated Go, float scalars are aliases (`type Meters = float64`) so arithmetic needs no conversions. ID and integer scalars are defined types (`type EntityID string`, `type Tick int64`) so they cannot be mixed by accident.
- **No linters beyond the compilers.** The gate is `gofmt` + `go vet` + `tsc`. ESLint or Biome and staticcheck can be added by a later ADR without changing package boundaries.

## Consequences

- One `mise install` gives every contributor and CI the same toolchain. CI uses `jdx/mise-action` to read `mise.toml`.
- Upgrades are explicit commits to `mise.toml`, `go.mod` and `pnpm-lock.yaml`, and `make ci` gates them.

## Decided 2026-12-07 (Wave 0 review)

- The Wave 0B viewer uses Three.js 0.187.0 directly with WebGL2 and Vite 8.4.1. UI framework choices for the later observer panels remain with Wave 1E.
- GitHub Actions exercised the pinned toolchain and PostgreSQL 18.7 service on the approved viewer commit. [CI run](https://github.com/Neofox/symbios/actions/runs/47834770866)
