// IAM and bcrypt enforce byte lengths, not JavaScript UTF-16 character counts.
export function validInitialPassword(value: string): boolean {
  const bytes = new TextEncoder().encode(value).byteLength;
  return bytes >= 14 && bytes <= 72;
}
