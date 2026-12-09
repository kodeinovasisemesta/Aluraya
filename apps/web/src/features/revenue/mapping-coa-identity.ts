export type MappingIdentity = { id: string; kind: "ar" | "cash"; version: number };

/** Review results must describe exactly the mapping revision currently shown. */
export function reviewMatchesMapping(actual: MappingIdentity | null | undefined, expected: MappingIdentity): boolean {
  return !!actual && actual.id === expected.id && actual.kind === expected.kind && actual.version === expected.version;
}
