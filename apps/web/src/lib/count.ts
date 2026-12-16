/** Label hitungan dari satu halaman API: bila halaman penuh, jumlah sebenarnya bisa lebih banyak. */
export function countLabel(count: number, limit: number): string {
  return count >= limit ? `${limit}+` : String(count);
}
