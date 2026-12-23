import test from "node:test";
import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import {
  canRequest,
  closeAction,
  consultKindPhrase,
  requestKinds,
  responseChoices
} from "../src/features/episodes/consult-rules.ts";
import { permittedPath } from "../src/lib/api/proxy-policy.ts";

const row = (over = {}) => ({
  kind: "consult",
  status: "requested",
  requested_by: "dpjp",
  to_user_id: "konsulen",
  ...over
});

test("F3: alih DPJP hanya untuk rawat inap", () => {
  assert.deepEqual(requestKinds("inpatient"), ["consult", "co_care", "transfer"]);
  assert.deepEqual(requestKinds("emergency"), ["consult", "co_care"]);
});

test("F3: hanya DPJP pada episode berjalan yang mengajukan", () => {
  assert.equal(canRequest({ role: "dpjp", episode: { open: true } }), true);
  assert.equal(canRequest({ role: "dpjp", episode: { open: false } }), false);
  assert.equal(canRequest({ role: "team", episode: { open: true } }), false);
  assert.equal(canRequest({ role: "admin", episode: { open: true } }), false);
});

test("F3: jawaban dokter tujuan sesuai jenis", () => {
  assert.deepEqual(responseChoices(row(), "konsulen"), ["answer", "decline"]);
  assert.deepEqual(responseChoices(row({ kind: "transfer" }), "konsulen"), ["accept", "decline"]);
  assert.deepEqual(responseChoices(row(), "dpjp"), []);
  assert.deepEqual(responseChoices(row({ status: "answered" }), "konsulen"), []);
});

test("F3: batal saat menunggu, akhiri rawat bersama", () => {
  assert.equal(closeAction(row(), "dpjp", "dpjp"), "cancel");
  assert.equal(closeAction(row(), "konsulen", "team"), null);
  assert.equal(closeAction(row({ kind: "co_care", status: "accepted" }), "konsulen", "team"), "end");
  assert.equal(closeAction(row({ status: "answered" }), "dpjp", "dpjp"), null);
});

test("F3: alamat API konsultasi diizinkan proxy", () => {
  for (const path of [
    "frontdesk/episodes/e1/consultations",
    "frontdesk/episodes/e1/consultation-candidates",
    "frontdesk/episodes/consultation-inbox",
    "frontdesk/episodes/consultations/c1/respond",
    "frontdesk/episodes/consultations/c1/close"
  ]) {
    assert.equal(permittedPath(path.split("/")), true, path);
  }
  assert.equal(permittedPath(["frontdesk", "episodes", "consultations", "c1", "delete"]), false);
});

test("F3: singkatan DPJP tetap huruf besar di tombol", () => {
  assert.equal(consultKindPhrase("transfer"), "alih DPJP");
  assert.equal(consultKindPhrase("co_care"), "rawat bersama");
});

test("F3: kotak permintaan mengikuti izin, bukan nama peran", async () => {
  const board = await readFile(new URL("../src/features/episodes/board.tsx", import.meta.url), "utf8");
  assert.match(board, /permissions\.includes\("episodes\.clinical"\) && <ConsultationInbox/);
});
