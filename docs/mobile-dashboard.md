# Dashboard staff

`GET /api/v1/dashboard` dengan header `Authorization: Bearer TOKEN`. Tidak membutuhkan body.

Contoh `data` dalam respons sukses HTTP 200:

```json
{
  "user": {"id":1,"employee_code":"EMP001","name":"Staff","email":"","roles":["staff"],"permissions":[],"avatar_url":null},
  "stats": {"conversations":3,"unread_messages":7,"outlets":1},
  "outlets": [{"id":1,"name":"Outlet Utama","is_hrd":false}],
  "announcements": []
}
```

`user` mengikuti kontrak API profil, termasuk departemen/jabatan jika diisi. `outlets` hanya berisi penugasan aktif pengguna. Percakapan dan pesan belum dibaca dihitung dari keanggotaan yang belum ditinggalkan; pesan sendiri dan pesan terhapus tidak dihitung sebagai belum dibaca.

`announcements` berisi maksimal lima pengumuman terbit dengan ID terbaru untuk semua outlet atau outlet aktif pengguna. Tanpa izin `announcements.view`, array kosong. Pengumuman draf, terjadwal di masa depan, dan outlet lain tidak ditampilkan, termasuk ketika pengguna memiliki peran admin. Gunakan API pengumuman untuk daftar selanjutnya.

Respons mengikuti `success`, `message`, `data`, `meta`. HTTP 401 berarti sesi tidak valid; HTTP 500 berarti data gagal dimuat. Tidak ada statistik administrasi perusahaan dalam respons dashboard mobile. Muat ulang saat beranda dibuka kembali atau setelah notifikasi relevan; hindari polling terlalu sering.
