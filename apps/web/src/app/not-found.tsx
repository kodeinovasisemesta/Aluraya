import Link from "next/link";

export default function NotFound() {
  return <main style={{ maxWidth: 560, margin: "120px auto", padding: 24 }}>
    <h1>Halaman tidak ditemukan</h1><p>Alamat ini belum tersedia di ruang kerja Aluraya.</p>
    <Link href="/workspace">Kembali ke ruang kerja</Link>
  </main>;
}
