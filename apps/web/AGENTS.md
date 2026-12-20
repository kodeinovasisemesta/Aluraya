<!-- BEGIN:nextjs-agent-rules -->

## This is NOT the Next.js you know

This version has breaking changes — APIs, conventions, and file structure may all differ from your training data. Read the relevant guide in `node_modules/next/dist/docs/` (resolved from this file's directory; in monorepos the `next` package may not be visible from the repo root) before writing any code. Heed deprecation notices.

This block is written and re-added by `next dev` — verify at `node_modules/next/dist/server/lib/generate-agent-files.js`. Removing it from a diff only re-creates the uncommitted change; committing it with your work keeps the tree clean.

<!-- END:nextjs-agent-rules -->

## Format kode (Prettier)

Aturan ini mengikuti aturan 7 di `docs/RENCANA-INDUK.md`: rapikan hanya file yang sedang disentuh.

- Konfigurasi ada di `.prettierrc.json`: lebar 120 kolom, kutip ganda, titik koma, tanpa koma di akhir, panah tanpa kurung untuk satu parameter, akhir baris LF.
- Sebelum commit, format file web yang kamu ubah saja:
  - `npm run web:format` dari root, atau `npm run format:changed` dari `apps/web`. Ini memformat perubahan yang belum di-commit (staged, unstaged dan file baru).
  - Untuk satu branch penuh: `npm run web:format -- --base origin/staging`.
  - Untuk memeriksa tanpa mengubah: `npm run web:format-check`.
- Jangan menjalankan `prettier --write .` atau memformat seluruh folder. File yang tidak diubah dibiarkan dengan tata letak lamanya, supaya diff tetap kecil dan mudah ditinjau.
- Kalau sebuah file disentuh untuk perubahan kecil dan formatnya menghasilkan diff besar, commit format itu terpisah dengan pesan `style(web): format <file>` sebelum commit perubahan isinya.
- Format tidak menggantikan ESLint. `npm run web:lint` tetap harus lulus.
