# ADR 0002: Contracts and code generation

**Status:** Accepted (Wave 0A). **Source:** docs/architecture.md §3; rules in contracts/README.md.

## Context

Go and TS must agree on every message, and parallel agents must not invent competing DTOs. Off-the-shelf generators handle JSON Schema 2020-12 unions, nullability and bounds inconsistently across the two languages.

## Decision

- **Canonical:** JSON Schema 2020-12 in `contracts/v1/`, restricted to a subset that both bindings and both validators handle identically. The subset is enforced by lint in `tools/contractgen`, with tests in `tools/contractgen/lint_test.go`.
- **Generator:** `tools/contractgen` is small, in-repo, Go only, with no third-party code generator. It emits:
  - Go types using `encoding/json/v2`:
    - optional fields are pointers with `omitzero`;
    - unions are structs with one pointer per variant, plus `MarshalJSONTo` / `UnmarshalJSONFrom` that read the discriminator and reject unknown members;
    - enums get constants, `Values` and `Valid()`.
  - Go helpers `Validate`, `Decode[T]` and `Encode`, which validate before every encode and after every decode using santhosh-tekuri/jsonschema v6.
  - TS interfaces and union types, a registry, the schema documents, and typed fixtures as TS modules. TS 7 widens literal types in JSON imports, so fixtures are generated as code.
  - TS validation through Ajv 2020 in strict mode (`strictTypes` and `strictRequired` relaxed, because the subset's "exactly one of" `oneOf` uses required-only branches).
- **Drift check:** `contractgen -check` (`make check-gen`) fails CI if any generated file differs or is stale.
- **Fixtures** are part of the contract:
  - valid fixtures must validate and round-trip (decode → encode → deep-equal) in Go and validate in TS;
  - invalid fixtures must be rejected at `expectPath`;
  - stream fixtures replay through `StreamTracker`.

## Consequences

- The generator is roughly 1.5k lines that the foundation owner maintains. The trade is predictable output and no dependency on tool releases.
- Unions and optionality are explicit in both languages. Go code switches on non-nil variant pointers.
- The subset excludes `format`, maps, `allOf`, conditionals and inline types. A schema that needs them is a design smell, or it needs an ADR to extend the generator.

## Alternatives

- quicktype / oapi-codegen / openapi-typescript: these were not run in this environment. In our experience they handle 2020-12 `oneOf`, omission semantics and Go nullability inconsistently. Revisit if the generator becomes a burden.
- Protobuf: the observer would need a JSON mapping anyway, and OpenAI Structured Outputs consume JSON Schema directly.

## Open

- Whether to publish the schemas under a real `$id` host once a public API exists. `symbios.invalid` never resolves, which is deliberate.
