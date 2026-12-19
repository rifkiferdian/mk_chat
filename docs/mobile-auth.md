# Autentikasi Flutter

Base URL pengembangan: `http://localhost:8080/api/v1`.

Untuk Chrome, jalankan Flutter dengan `flutter run -d chrome --web-port=5173`.
Backend mengizinkan origin `http://localhost:5173` secara default.
Atur `CORS_ALLOWED_ORIGINS` di `.env` untuk menggantinya; pisahkan beberapa origin dengan koma, tanpa slash penutup. Restart backend setelah mengubah konfigurasi.

## Login

`POST /auth/login`, header `Content-Type: application/json`:

```json
{"identity":"EMP001","password":"Password123"}
```

Identity menerima kode pegawai atau email jika sudah diisi. Akun harus sudah diaktifkan melalui undangan.

Respons sukses HTTP 200:

```json
{"success":true,"message":"Login berhasil","data":{"user":{"id":1,"employee_code":"EMP001","name":"Nama Staff","email":"","is_active":true},"access_token":"TOKEN","token_type":"Bearer","expires_in":86400},"meta":{}}
```

Objek user dapat memiliki field profil tambahan. `expires_in` mengikuti konfigurasi server, bukan selalu 86400.

## Memeriksa sesi

`GET /auth/me`, header `Authorization: Bearer TOKEN`.
HTTP 200 mengembalikan `data.user`. HTTP 401 berarti sesi tidak valid, kedaluwarsa, dicabut, atau akun dinonaktifkan.

## Memperbarui token

`POST /auth/refresh`, header `Authorization: Bearer TOKEN`, tanpa body.
HTTP 200 mengembalikan `data.access_token`, `data.token_type`, dan `data.expires_in`.
Simpan token baru untuk menggantikan token lama. Token lama langsung tidak berlaku.
Refresh harus dilakukan sebelum token kedaluwarsa; tidak ada refresh token terpisah.
Jalankan satu refresh pada satu waktu agar permintaan bersamaan tidak memakai token lama.

## Logout

`POST /auth/logout`, header `Authorization: Bearer TOKEN`, tanpa body.
HTTP 200 berarti sesi tersebut sudah dicabut di server. Hapus token di klien.
HTTP 401 berarti token tidak lagi valid; hapus token di klien juga.

## Penanganan klien

- Respons memakai bentuk `success`, `message`, `data`, `meta`.
- HTTP 400: data permintaan tidak valid; 401: gagal autentikasi; 429: batas percobaan login, ikuti header `Retry-After`; 500: gangguan server.
- Flutter memakai header bearer untuk me, refresh, dan logout. Tidak perlu mengirim cookie atau CSRF pada alur bearer.
- Pada perangkat mobile, simpan token dalam penyimpanan aman perangkat. Hindari mencetak token atau password ke log.
- Android Emulator memakai host `10.0.2.2`; HP fisik memakai IP PC pada jaringan yang sama. Produksi memakai HTTPS.
