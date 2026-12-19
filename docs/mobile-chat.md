# Chat Flutter dan Postman

Base URL: `http://localhost:8080/api/v1`. REST memakai Authorization → Bearer Token di Postman. Semua respons REST menggunakan `success`, `message`, `data`, `meta`.

## Membuka percakapan

1. `GET /chat/people?q=andi`: cari kontak. Foto kontak melalui URL avatar yang dikembalikan, dengan header bearer.
2. `POST /chat/direct`, raw JSON `{"user_id":8}`: dapatkan ID percakapan dari `data.id`.
3. `GET /chat/conversations`: daftar percakapan milik pengguna, termasuk type DIRECT/GROUP dan preview.
4. `GET /chat/unread`: angka belum dibaca.
5. `GET /chat/conversations/12/messages`: maksimal 50 pesan terbaru, urutan terbaru dahulu. Flutter membalik urutan untuk timeline bila diperlukan.
6. Untuk pesan lebih lama, kirim `?before_id=ID_PESAN_TERLAMA`. Hasil kosong berarti tidak ada riwayat lagi.

## Kirim pesan dari Postman

`POST /chat/conversations/12/messages`, Body → raw → JSON:

```json
{
  "client_message_id":"f5af9085-939c-4a37-8f68-b0584eec7ee1",
  "body":"Halo dari aplikasi mobile"
}
```

Gunakan UUID baru untuk setiap pesan baru. Saat retry pesan yang sama, gunakan UUID yang sama untuk mencegah penyimpanan ganda. Untuk membalas, tambahkan `reply_to_message_id`. ID percakapan diambil dari URL. Isi teks maksimal 4000 karakter.

HTTP 200 berisi pesan tersimpan di `data`; gunakan ID pesan server untuk deduplikasi event WebSocket dan respons HTTP. Jangan mengirim pesan yang sama lewat REST dan WebSocket sekaligus. Keduanya menyimpan melalui alur yang sama dan memublikasikan event kepada anggota.

## WebSocket

Alamat lokal `ws://localhost:8080/api/v1/chat/ws`; produksi memakai `wss://`.

- Android/iOS dan Postman: header `Authorization: Bearer TOKEN` saat handshake.
- Flutter Chrome: tawarkan subprotocol `mk-chat` dan `bearer.TOKEN`. Server hanya memilih `mk-chat`, tidak mengembalikan token sebagai subprotocol. Origin Flutter harus ada pada `CORS_ALLOWED_ORIGINS`, misalnya `http://localhost:5173`. Token tidak dikirim dalam URL. Hindari mencatat header handshake berisi token.

Contoh browser:

```javascript
const ws = new WebSocket('ws://localhost:8080/api/v1/chat/ws', ['mk-chat', 'bearer.' + token]);
```

Payload kirim melalui WebSocket:

```json
{"conversation_id":12,"client_message_id":"f5af9085-939c-4a37-8f68-b0584eec7ee1","body":"Halo"}
```

Event pesan masuk: `{"type":"message.created","message":{...}}`. Cocokkan `message.client_message_id` dengan pesan pending dan deduplikasi berdasarkan `message.id`. Kegagalan dikirim sebagai `message.error` dengan `client_message_id` dan `error`. Event lain mencakup `message.updated`, `message.flags`, dan `conversation.read`.

Setelah refresh token, sambungkan ulang WebSocket dengan token baru. Setelah reconnect, muat ulang daftar, unread, dan riwayat; `/chat/notifications` menyediakan pemulihan notifikasi sesuai cursor. Koneksi WebSocket memerlukan sesi valid dan dibatasi delapan koneksi per akun.

## Baca, lampiran, dan aksi pesan

- `POST /chat/conversations/12/read`: JSON `{"last_message_id":175}` setelah pesan benar-benar tampil.
- `GET /chat/conversations/12/receipts`: marker baca chat pribadi.
- `PATCH /chat/conversations/12/messages/175`: JSON `{"body":"Teks revisi"}`, pesan sendiri dalam dua menit.
- `PUT /chat/conversations/12/messages/175/flags/star`: JSON `{"enabled":true}`, atau false untuk menghapus bookmark. Kind `pin` untuk sematan sesuai izin.
- `POST /chat/attachments`: multipart upload; periksa kontrak lampiran backend sebelum integrasi, bukan endpoint teks di atas.
- `GET /chat/groups/12`: informasi grup; pembuatan grup melalui `POST /chat/groups` sesuai permission.

HTTP 400 data tidak valid, 401 sesi tidak valid, 404 percakapan/pesan tidak tersedia bagi pengguna, 409 batas waktu edit, 500 gangguan server. Bearer REST tidak membutuhkan CSRF. Push notification belum termasuk alur ini.
