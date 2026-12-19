# Pengumuman dan bookmark mobile

Semua request memakai `Authorization: Bearer TOKEN`. Base URL Postman: `http://localhost:8080`. Respons JSON mengikuti `success`, `message`, `data`, `meta`.

## Pengumuman staff

- `GET /api/v1/mobile/announcements`: daftar terbit, 20 item per halaman, ID terbaru dahulu.
- `GET /api/v1/mobile/announcements?q=jadwal&outlet=global`: pencarian dan filter semua outlet. Gunakan ID outlet sebagai nilai `outlet` untuk outlet tertentu.
- `GET /api/v1/mobile/announcements?outlet=mine`: hanya pengumuman outlet aktif tempat pengguna menjadi anggota, tanpa pengumuman umum. Filter diterapkan sebelum pagination.
- `GET /api/v1/mobile/announcements?before_id=123`: halaman selanjutnya; ambil nilainya dari `data.next_cursor` bila `data.has_more=true`.
- `GET /api/v1/mobile/announcements/meta`: pilihan outlet aktif milik pengguna.
- `GET /api/v1/mobile/announcements/123`: detail dengan isi lengkap. Daftar hanya menyertakan 240 karakter awal isi.

`data` pada daftar berisi `items`, `has_more`, dan `next_cursor`. Item memuat `id`, `title`, `content`, `outlet_id`, `outlet_name`, `author_name`, `published_at`, serta waktu pencatatan. `outlet_id=null` berarti semua outlet.

Memerlukan izin `announcements.view`. Endpoint mobile selalu memakai aturan pembaca staff, termasuk bagi admin: tidak menampilkan draf, jadwal masa depan, atau pengumuman outlet lain. Parameter `status` tidak mengubah batas ini. Detail yang tidak dapat diakses mengembalikan 404.

## Bookmark pesan

- `GET /api/v1/chat/bookmarks`: 50 item per halaman, waktu penyimpanan terbaru dahulu.
- `GET /api/v1/chat/bookmarks?q=rapat&kind=GROUP`: pencarian dan filter grup. `kind` dapat dikosongkan atau diisi `DIRECT`/`GROUP`.
- Halaman berikutnya: kirim `cursor` menggunakan nilai `data.next_cursor` jika `data.has_more=true`. Masukkan melalui tab Params Postman agar encoding benar.

`data` berisi `items`, `has_more`, dan `next_cursor`. Item memuat `id` (ID pesan), `conversation_id`, `conversation_type`, `conversation_name`, `sender_id`, `sender_name`, `body`, `created_at`, `saved_at`.

Untuk memberi atau menghapus bintang, gunakan `PUT /api/v1/chat/conversations/CONVERSATION_ID/messages/MESSAGE_ID/flags/star`, Body raw JSON:

```json
{"enabled":false}
```

Gunakan `true` untuk menyimpan. Setelah menghapus, muat ulang daftar bookmark. Bookmark hanya milik pengguna yang login dan pesan dari percakapan yang masih dapat diakses. Membuka percakapan memakai `conversation_id`; ID pesan dapat dipakai untuk menyorot pesan ketika riwayat sudah dimuat.

HTTP 400 berarti filter/data tidak valid, 401 sesi tidak valid, 403 izin ditolak, dan 500 gangguan server. Semua permintaan bearer ini tidak memerlukan cookie atau CSRF.
