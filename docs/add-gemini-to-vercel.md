# Menambahkan kunci Gemini ke Vercel

## Cara 1 — Via dashboard Vercel (paling mudah)
1. Buka project di [vercel.com](https://vercel.com) lalu pilih **Settings > Environment Variables**.
2. Tambahkan variabel environment:
   - Key: `GEMINI_API_KEY`
   - Value: `<kunciGeminiKamu>`
   - Environments: Development + Production (sesuai kebutuhan)
3. Simpan. Deploy ulang (atau tunggu deploy otomatis) agar variabel aktif.

## Cara 2 — Via CLI Vercel
Pastikan `vercel` CLI terinstal dan kamu sudah login (`vercel login`).

Tambahkan satu per satu:
```bash
npx vercel env add GEMINI_API_KEY
npx vercel env add GEMINI
```
CLI akan meminta nilai variabel dan lingkungan (development / preview / production).

## Catatan
- Backend Go membaca `GEMINI_API_KEY` terlebih dahulu, lalu `GEMINI` sebagai fallback. Cukup isi salah satu; jika keduanya kosong, `/api/models` dan `/api/chat` akan mengembalikan pesan “Gemini API key not configured”.
- Frontend sudah mengirim kunci dari input pengguna lewat header `X-Gemini-Key`, jadi pengujian lokal di browser tetap bisa pakai kunci yang dimasukkan user tanpa mengubah variabel Vercel.
