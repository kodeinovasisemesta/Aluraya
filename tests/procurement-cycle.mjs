import { isolatedTests } from "./isolated-modules.mjs";

isolatedTests("procurement", ["supply", "finance", "diagnostics"],
  "^(TestPurchaseCreditToLedger|TestProcurementToLedger|TestSupplyInventoryIntegration|TestFixedAssetPurchase|TestSupplierDocumentsIntegration|TestEquipmentLifecycle|TestEquipmentScheduling|TestWarehouseToLedger|TestStockTransferCustody|TestDiagnosticsIntegration)$");
console.log("Pengadaan lulus dari anggaran hingga buku besar, termasuk retur dan nota kredit. Saldo utang dan penampung pembelian kembali nol. Kelayakan alat, jadwal poli dan radiologi lulus uji. Transfer, stok minimum, opname, pemusnahan dan jurnal persediaan sesuai.");
