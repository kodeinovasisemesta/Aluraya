import test from "node:test";
import assert from "node:assert/strict";
import { canAttachDocuments, documentKindLabels, documentsOpen, fileProblem, fileSize } from "../src/features/episodes/documents-rules.ts";

const open = { status: "active", administrative_status: "registered" };

test("documents change until the episode is cancelled or administratively completed", () => {
  assert.equal(documentsOpen(open), true);
  assert.equal(documentsOpen({ ...open, status: "exited" }), true);
  assert.equal(documentsOpen({ ...open, status: "cancelled" }), false);
  assert.equal(documentsOpen({ ...open, administrative_status: "completed" }), false);
});

test("uploading needs files.write on an open episode", () => {
  assert.equal(canAttachDocuments(open, ["episodes.read", "files.write"]), true);
  assert.equal(canAttachDocuments(open, ["episodes.read"]), false);
  assert.equal(canAttachDocuments({ ...open, administrative_status: "completed" }, ["files.write"]), false);
});

test("file checks match the private file store", () => {
  assert.match(fileProblem(null), /Pilih berkas/);
  assert.match(fileProblem({ size: 0, type: "application/pdf" }), /Pilih berkas/);
  assert.match(fileProblem({ size: 11 * 1024 * 1024, type: "application/pdf" }), /10 MB/);
  assert.match(fileProblem({ size: 100, type: "application/zip" }), /PDF, JPEG, PNG/);
  assert.equal(fileProblem({ size: 100, type: "image/jpeg" }), "");
});

test("every server document kind has a label", () => {
  assert.deepEqual(Object.keys(documentKindLabels).sort(), ["consent", "coverage", "external_result", "identity", "other", "referral"]);
  assert.equal(fileSize(2048), "2 KB");
  assert.equal(fileSize(3 * 1024 * 1024), "3.0 MB");
});
