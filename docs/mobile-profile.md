# Profil Flutter

Semua endpoint memerlukan `Authorization: Bearer TOKEN`. Respons JSON mengikuti `success`, `message`, `data`, `meta`. Identitas pengguna diambil dari sesi, sehingga klien tidak mengirim ID pengguna.

## Melihat profil

`GET /api/v1/profile` mengembalikan objek profil di `data`:

```json
{"id":1,"employee_code":"EMP001","name":"Staff","email":"","phone":"08123456789","job_title":"Kasir","bio":"","department":"Operasional","roles":["staff"],"permissions":[],"avatar_url":null}
```

Email boleh kosong. Field opsional seperti departemen dapat tidak disertakan jika belum diisi. `avatar_url` bernilai null bila belum ada foto; bila ada, nilainya `/api/v1/profile/avatar`. Gabungkan dengan origin server dan kirim header bearer saat mengambil gambar. Path file penyimpanan dan hash password tidak dikirim.

## Mengubah profil

`PATCH /api/v1/profile`, header `Content-Type: application/json`:

```json
{"name":"Nama Staff","phone":"08123456789","job_title":"Kasir","bio":"Tentang saya"}
```

Nama wajib, 2–150 karakter. Telepon maksimal 30, jabatan 120, bio 500. Field opsional yang tidak dikirim atau bernilai null dipertahankan; kirim string kosong untuk mengosongkannya. Respons 200 berisi profil terbaru. Kode pegawai, email, departemen, role, dan permission dikelola admin.

## Foto profil

- `POST /api/v1/profile/avatar`: multipart form dengan field file `avatar`, maksimal 5 MB, JPG/PNG/WEBP. Respons 200 berisi `data.avatar_url`.
- `GET /api/v1/profile/avatar`: mengembalikan gambar; 404 jika belum ada foto.

## Password dan perangkat

- `POST /api/v1/profile/password`: JSON `current_password` dan `new_password`. Password baru minimal 6 karakter, hanya huruf dan angka. Sesi perangkat lain dicabut; sesi saat ini dipertahankan.
- `GET /api/v1/profile/sessions`: daftar sesi aktif milik pengguna, termasuk `is_current`.
- `DELETE /api/v1/profile/sessions/:id`: mencabut sesi perangkat lain milik pengguna. Sesi saat ini harus ditutup lewat logout.

HTTP 400 berarti data tidak valid, 401 sesi tidak valid, 409 upaya mencabut sesi saat ini, 413 foto terlalu besar, 415 format foto tidak didukung, dan 500 gangguan server.
