import assert from "node:assert/strict";
import { test } from "node:test";
import { localDemoEnabled, loginPayload, showVerification } from "../src/features/auth/login-policy.ts";

const demo = " Demo@ALURAYA.local ";

test("the normal login form is preserved unless the server explicitly permits demo sign-in", () => {
  for (const policy of [null, undefined, false, {}, { local_demo_password_only: "true" }, { local_demo_password_only: false }]) {
    assert.equal(localDemoEnabled(policy), false);
    assert.equal(showVerification(demo, localDemoEnabled(policy), false), true);
  }
  assert.equal(localDemoEnabled({ local_demo_password_only: true }), true);
});

test("hide verification fields on initial demo render and only for the exact demo domain", () => {
  for (const email of ["", "staff", demo]) assert.equal(showVerification(email, true, false), false);
  for (const email of ["staff@example.test", "staff@aluraya.local.example", "staff@sub.aluraya.local", "staff@example.test@aluraya.local"]) {
    assert.equal(showVerification(email, true, false), true);
  }
  assert.equal(showVerification(demo, true, true), true);
});

test("the submitted address controls whether autofilled credentials can be sent", () => {
  const data = new FormData();
  data.set("email", demo);
  data.set("password", "synthetic");
  data.set("mfa_code", "123456");
  data.set("recovery_code", "synthetic-recovery");
  const credentials = { email: demo.trim(), password: "synthetic" };
  assert.deepEqual(loginPayload(data, true, false), credentials);
  assert.deepEqual(loginPayload(data, true, true), { ...credentials, verify_mfa: true, mfa_code: "123456", recovery_code: "synthetic-recovery" });
  assert.deepEqual(loginPayload(data, false, true), { ...credentials, mfa_code: "123456", recovery_code: "synthetic-recovery" });
  data.set("email", "staff@example.test");
  assert.equal(loginPayload(data, true, false).mfa_code, "123456");
});

test("explicit verification preserves enrollment flow when no authenticator exists yet", () => {
  const data = new FormData();
  data.set("email", demo);
  data.set("password", "synthetic");
  assert.deepEqual(loginPayload(data, true, true), { email: demo.trim(), password: "synthetic", verify_mfa: true });
});
