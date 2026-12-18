"use client";
import { Box, Grid, HStack, Text } from "@chakra-ui/react";
import { Notice, PageIntro, useSession } from "@/components/platform/shell";

const modules=[
  ["Core & master", "Organisasi, MPI, katalog dan konfigurasi layanan.","T03–T04"],
  ["Frontdesk", "Jadwal, rawat jalan, IGD, permintaan inap, bed dan transfer tersedia untuk development. Aktivasi rawat inap memerlukan kesiapan keperawatan serta dukungan unit.","T06 / T13"],
  ["EMR", "Dokumen klinis, consent, order, e-resep, triase manual dan outcome bersumber tersedia. Hasil penunjang serta sumber asuhan dan eMAR terhubung ke workspace RME.","T07 / T13–T14"],
  ["Care", "Worklist shift, asuhan, handover, pathway dan eMAR tersedia. Layanan spesialis mengikuti tahap berikutnya.","T14 / T16"],
  ["Diagnostics", "Lab/radiologi manual, spesimen/studi, hasil dan amendemen tersedia. Adapter alat/PACS belum aktif; bank darah/patologi menyusul.","T09 / T15"],
  ["Pharmacy", "Formularium, telaah manual, racikan, dispensing, retur dan recall tersedia. Pemberian aktual terhubung melalui Care/eMAR dengan sumber penyerahan serta rekonsiliasi.","T03 / T10 / T14"],
  ["Supply & Operations", "Item/batch, saldo, reservasi dan ledger tersedia. Pengadaan, aset, CSSD, gizi dan linen menyusul.","T08 / T17–T18"],
  ["Revenue & Finance", "Tarif, invoice, kas/deposit/refund, klaim manual dan biaya okupansi kamar tersedia. Intent akuntansi menunggu proses buku besar/ERP berikutnya.","T05 / T11 / T13 / T19"],
  ["Kesiapan pilot", "Scope, bukti, temuan, reviewer dan manifest keputusan tersedia. UAT RS, pelatihan serta aktivasi unit tetap memerlukan penerimaan pemilik proses.","T12"],
  ["People", "Staf dan privilege tersedia; roster, presensi dan payroll menyusul.","T03 / T20"],
  ["Quality", "Intake insiden/keluhan dan kontrol dokumen tersedia; PPI dan mutu lanjutan menyusul.","T03 / T21"],
  ["Patient", "Portal pasien/wali, CRM dan telemedicine.","T22"],
  ["Insight", "Dashboard, laporan regulator dan analitik.","T23"]
];
const availability:Record<string,string>={"Diagnostics":"Manual T09 tersedia","Supply & Operations":"Ledger T08 tersedia","EMR":"RME dan asuhan terhubung","Care":"Keperawatan dan eMAR tersedia","Frontdesk":"IGD dan ADT tersedia","Revenue & Finance":"Billing dan klaim tersedia","Kesiapan pilot":"Rehearsal tersedia","Core & master":"T03–T04 tersedia","Pharmacy":"Dispensing tersedia","People":"Master T03 tersedia","Quality":"Intake tersedia"};
export default function Page(){
  const session = useSession();
  if (session.mfa_setup_required || !session.permissions.includes("identity.users.read")) {
    return <Notice>Akses peta modul belum tersedia untuk sesi ini.</Notice>;
  }
  return <><PageIntro eyebrow="ALURAYA / PETA MODUL" title="Tumbuh dalam satu alur." description="Kemampuan tersedia untuk development sesuai cakupan tahap aktif. Penerimaan klinis, data, petugas dan dukungan operasional ditelaah pada paket pilot sebelum aktivasi unit."/><Grid templateColumns={{base:"1fr",md:"repeat(2,1fr)",xl:"repeat(3,1fr)"}} gap="5">{modules.map(([title,desc,stage])=><Box key={title} bg="white" border="1px solid #DBE1E6" borderRadius="xl" p="6"><HStack justify="space-between" mb="4" flexWrap="wrap" gap="2"><Text fontSize="10px" color="brand.600" fontWeight="600">{stage}</Text><Text fontSize="10px" color="#7E8991" bg="#ECF0F3" px="2" py="1" borderRadius="full">{availability[title]??"Direncanakan"}</Text></HStack><Text as="h2" fontSize="15px" fontWeight="600" mb="3">{title}</Text><Text color="#7F8990" fontSize="12px" lineHeight="1.8">{desc}</Text></Box>)}</Grid></>;}
