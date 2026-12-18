import type { Patient, PatientInput, RelatedPerson } from "./types";

export type PatientErrors = Record<string, string>;

const byteLength = (text: string) => new TextEncoder().encode(text).length;
const dayWIB = new Intl.DateTimeFormat("sv-SE", { timeZone: "Asia/Jakarta" });

export function patientFormValues(data: FormData, now = new Date()) {
  const text = (key: string) => String(data.get(key) ?? "").trim();
  const errors: PatientErrors = {};
  const fields: Record<string, string> = {};
  const input: PatientInput = {
    name: text("name"), birth_date: text("birth_date") || null, sex: text("sex") as Patient["sex"],
    identity_status: text("identity_status") as Patient["identity_status"],
    identity_kind: text("identity_kind") as Patient["identity_kind"],
    verification_source: text("verification_source"), evidence_note: text("evidence_note"),
    phone: text("phone"), email: text("email"), address: text("address"),
    infant_of_patient_id: text("identity_kind") === "infant" ? text("infant_of_patient_id") || null : null,
    identifiers: [], related_people: [],
  };

  function length(key: string, label: string, min: number, max: number, value = text(key)) {
    if (!value && min) errors[key] = `${label} wajib diisi.`;
    else if (value.length < min) errors[key] = `${label} minimal ${min} karakter.`;
    else if (byteLength(value) > max) errors[key] = `${label} terlalu panjang. Persingkat isi kolom ini.`;
  }
  function contact(prefix: string, owner: string) {
    const phone = prefix + "phone", email = prefix + "email";
    length(phone, "Telepon " + owner, 0, 40);
    if (text(phone) && text(phone).replace(/\D/g, "").length < 5) {
      errors[phone] = `Telepon ${owner} harus berisi minimal 5 digit atau dikosongkan.`;
    }
    length(email, "Email " + owner, 0, 254);
    if (text(email) && !/^[^\s@.]+(?:\.[^\s@.]+)*@[^\s@]+$/.test(text(email))) {
      errors[email] = `Periksa format email ${owner}, misalnya nama@contoh.id.`;
    }
  }

  length("name", "Nama pasien atau label sementara", 2, 200, input.name.replace(/\s+/g, " "));
  if (input.birth_date) {
    const day = input.birth_date;
    const date = new Date(day + "T00:00:00Z");
    if (!/^\d{4}-\d{2}-\d{2}$/.test(day) || !Number.isFinite(date.getTime()) || date.toISOString().slice(0, 10) !== day) {
      errors.birth_date = "Lengkapi tanggal lahir pasien atau kosongkan jika belum diketahui.";
    } else if (day < "1800-01-01" || day > dayWIB.format(now)) {
      errors.birth_date = "Tanggal lahir harus antara 1 Januari 1800 dan hari ini (WIB).";
    }
  }
  if (input.identity_kind === "unknown" && input.identity_status !== "temporary") {
    errors.identity_status = "Pilih status Identitas sementara untuk pasien yang belum dikenal.";
  }
  if (input.identity_status === "verified" && input.verification_source === "unknown") {
    errors.verification_source = "Pilih sumber verifikasi untuk identitas terverifikasi.";
  }
  length("evidence_note", "Catatan bukti", input.identity_status === "verified" ? 5 : 0, 500);
  contact("", "pasien");
  length("address", "Alamat pasien", 0, 2000);

  // Row keys survive deletion. Only submitted rows have an index in the API payload.
  const seen = new Set<string>();
  for (const [i, key] of data.getAll("identifier_rows").entries()) {
    const prefix = `identifier.${key}.`, label = `Pengenal ke-${i + 1}`;
    const system = text(prefix + "system"), value = text(prefix + "value");
    if (!value && (!system || system.toLowerCase() === "nik")) continue;
    const index = input.identifiers.length;
    fields[`identifiers.${index}.system`] = prefix + "system";
    fields[`identifiers.${index}.value`] = prefix + "value";
    if (!/^[a-z][a-z0-9:./_-]{0,99}$/.test(system.toLowerCase())) {
      errors[prefix + "system"] = `${label} perlu jenis yang diawali huruf tanpa spasi, misalnya nik atau paspor.`;
    }
    const claim = system.toLowerCase() + "\0" + value.replace(/\s+/g, " ").toUpperCase();
    length(prefix + "value", "Nilai pengenal ke-" + (i + 1), 1, 160, value);
    if (system.toLowerCase() === "nik" && !/^\d{16}$/.test(value)) {
      errors[prefix + "value"] = `NIK pada pengenal ke-${i + 1} harus tepat 16 digit tanpa spasi.`;
    } else if (seen.has(claim)) {
      errors[prefix + "value"] = `${label} sudah diisi sebelumnya. Periksa atau hapus baris ini.`;
    } else if (index >= 20) {
      errors[prefix + "value"] = "Maksimal 20 pengenal. Hapus baris yang berlebih.";
    }
    seen.add(claim);
    input.identifiers.push({ system, value });
  }

  for (const [i, key] of data.getAll("related_rows").entries()) {
    const prefix = `related.${key}.`, owner = `penanggung jawab ke-${i + 1}`;
    const row: RelatedPerson = {
      name: text(prefix + "name"), relationship: text(prefix + "relationship"),
      related_patient_id: text(prefix + "related_patient_id") || null,
      phone: text(prefix + "phone"), email: text(prefix + "email"),
      evidence_type: text(prefix + "evidence_type"), evidence_reference: text(prefix + "evidence_reference"),
    };
    for (const field of ["name", "relationship", "phone", "email", "evidence_type", "evidence_reference", "valid_from", "valid_until"]) {
      fields[`related_people.${i}.${field}`] = prefix + field;
    }
    length(prefix + "name", "Nama " + owner, 2, 200);
    length(prefix + "relationship", "Hubungan " + owner, 2, 80);
    contact(prefix, owner);
    length(prefix + "evidence_type", "Jenis bukti " + owner, 2, 80);
    length(prefix + "evidence_reference", "Referensi bukti " + owner, 2, 500);
    if (i >= 20) errors[prefix + "name"] = "Maksimal 20 hubungan. Hapus baris yang berlebih.";
    for (const field of ["valid_from", "valid_until"] as const) {
      const time = text(prefix + field);
      if (!time) continue;
      const date = new Date(time);
      if (Number.isFinite(date.getTime())) row[field] = date.toISOString();
      else errors[prefix + field] = `Lengkapi tanggal dan waktu ${owner} atau kosongkan kolom ini.`;
    }
    const from = row.valid_from ? Date.parse(row.valid_from) : now.getTime();
    if (row.valid_until && Date.parse(row.valid_until) <= from) {
      errors[prefix + "valid_until"] = `Berlaku sampai untuk ${owner} harus setelah ${row.valid_from ? "waktu mulai" : "waktu sekarang"}. Kosongkan jika belum diketahui.`;
    }
    input.related_people.push(row);
  }
  return { input, errors, fields };
}
