import { Ajv2020, type ErrorObject, type ValidateFunction } from "ajv/dist/2020.js";
import { type ContractName, type ContractTypes, schemaLocations } from "./generated/registry.ts";
import { schemaDocuments } from "./generated/schemas.ts";

export interface ContractIssue {
  /** JSON Pointer into the validated instance ("" is the root). */
  readonly path: string;
  readonly message: string;
}

export type ValidationResult<T> =
  | { readonly ok: true; readonly value: T }
  | { readonly ok: false; readonly issues: readonly ContractIssue[] };

export class ContractValidationError extends Error {
  readonly contract: ContractName;
  readonly issues: readonly ContractIssue[];

  constructor(contract: ContractName, issues: readonly ContractIssue[]) {
    super(
      `${contract} failed schema validation: ${issues
        .slice(0, 5)
        .map((i) => `${i.path || "/"} ${i.message}`)
        .join("; ")}`,
    );
    this.name = "ContractValidationError";
    this.contract = contract;
    this.issues = issues;
  }
}

let ajv: Ajv2020 | undefined;
const validators = new Map<ContractName, ValidateFunction>();

function compiler(): Ajv2020 {
  if (!ajv) {
    // strict: reject unknown keywords; allErrors: report every failing path so
    // fixtures can assert the expected location. strictRequired is off because
    // "exactly one of" groups use oneOf branches holding only "required".
    ajv = new Ajv2020({ strict: true, strictTypes: false, strictRequired: false, allErrors: true });
    for (const schema of Object.values(schemaDocuments)) ajv.addSchema(schema);
  }
  return ajv;
}

function validatorFor(name: ContractName): ValidateFunction {
  let fn = validators.get(name);
  if (!fn) {
    const loc = schemaLocations[name];
    const found = compiler().getSchema(loc);
    if (!found) throw new Error(`contracts: schema ${loc} not registered`);
    fn = found;
    validators.set(name, fn);
  }
  return fn;
}

function toIssues(errors: readonly ErrorObject[] | null | undefined): ContractIssue[] {
  return (errors ?? []).map((e) => ({ path: e.instancePath, message: e.message ?? e.keyword }));
}

/** Validates an untrusted value against the named contract. */
export function validate<K extends ContractName>(name: K, data: unknown): ValidationResult<ContractTypes[K]> {
  const fn = validatorFor(name);
  if (fn(data)) return { ok: true, value: data as ContractTypes[K] };
  return { ok: false, issues: toIssues(fn.errors) };
}

/** Returns the value typed as the contract, or throws ContractValidationError. */
export function parse<K extends ContractName>(name: K, data: unknown): ContractTypes[K] {
  const result = validate(name, data);
  if (!result.ok) throw new ContractValidationError(name, result.issues);
  return result.value;
}

/** Parses JSON text and validates it against the named contract. */
export function parseJSON<K extends ContractName>(name: K, text: string): ContractTypes[K] {
  return parse(name, JSON.parse(text) as unknown);
}
