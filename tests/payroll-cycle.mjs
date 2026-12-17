import { isolatedTests } from "./isolated-modules.mjs";

isolatedTests("payroll", ["identity", "people", "finance"],
  "^(TestWorkforceSeparation|TestAttendanceInterval|TestAttendanceIntegration|TestPayrollWholeRupiah|TestPayrollCalendarWIB|TestPayrollToLedger)$");
console.log("Uji SDM, presensi, koreksi lembur, slip terbatas, akrual, pembayaran bank dan pembukuan lulus. Seluruh data uji sintetis.");
