// Presentation only. The API decides which credentials the account requires.
export function localDemoEnabled(policy: unknown): boolean {
  return !!policy && typeof policy === "object" && "local_demo_password_only" in policy &&
    policy.local_demo_password_only === true;
}

export function showVerification(email: string, localDemo: boolean, verify: boolean) {
  if (!localDemo || verify) return true;
  const address = email.trim().toLowerCase();
  if (!address.includes("@")) return false;
  return !/^[^@\s]+@aluraya\.local$/.test(address);
}

export function loginPayload(data: FormData, localDemo: boolean, verify: boolean) {
  // Password managers can update the input without a React change event.
  const email = String(data.get("email") ?? "").trim();
  const codes = showVerification(email, localDemo, verify);
  return {
    email, password: data.get("password"),
    ...(localDemo && verify ? { verify_mfa: true } : {}),
    ...(codes && data.get("mfa_code") ? { mfa_code: data.get("mfa_code") } : {}),
    ...(codes && data.get("recovery_code") ? { recovery_code: data.get("recovery_code") } : {}),
  };
}
