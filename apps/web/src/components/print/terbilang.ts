// Terbilang (B3): jumlah rupiah utuh dalam kata, untuk kuitansi.
const units = ["", "satu", "dua", "tiga", "empat", "lima", "enam", "tujuh", "delapan", "sembilan", "sepuluh", "sebelas"];

function below1000(n: number): string {
  if (n < 12) return units[n];
  if (n < 20) return `${units[n - 10]} belas`;
  if (n < 100) return `${units[Math.floor(n / 10)]} puluh ${units[n % 10]}`.trim();
  if (n < 200) return `seratus ${below1000(n - 100)}`.trim();
  return `${units[Math.floor(n / 100)]} ratus ${below1000(n % 100)}`.trim();
}

const scales = ["", "ribu", "juta", "miliar", "triliun"];

// Menerima rupiah utuh sebagai teks desimal ("123000" atau "123000.0000").
// Null bila bukan bilangan utuh nonnegatif atau di atas 999 triliun.
export function terbilang(value: string): string | null {
  const match = /^(\d{1,15})(?:\.0{1,4})?$/.exec(value.trim());
  if (!match) return null;
  let n = BigInt(match[1]);
  if (n === 0n) return "nol rupiah";
  const parts: string[] = [];
  for (let scale = 0; n > 0n; scale++, n /= 1000n) {
    const chunk = Number(n % 1000n);
    if (chunk === 0) continue;
    const words = scale === 1 && chunk === 1 ? "seribu" : `${below1000(chunk)} ${scales[scale]}`.trim();
    parts.unshift(words);
  }
  return `${parts.join(" ")} rupiah`;
}
