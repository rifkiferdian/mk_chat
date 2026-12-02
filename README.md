# Company Chat

Company Chat adalah modular monolith Go untuk chat internal satu perusahaan. Fondasi aplikasi mencakup konfigurasi environment, MariaDB migration/seed, bootstrap super-admin, structured logging, graceful shutdown, health check, serta autentikasi berbasis session.

## Prasyarat

- Go 1.25 atau stable yang kompatibel dengan `go.mod`
- Node.js 20+ dan npm (hanya untuk membangun asset)
- MariaDB 10.4.32+

## Menjalankan development

1. Buat database tanpa menghapus data yang sudah ada:

   ```sql
   CREATE DATABASE company_chat CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
   ```

2. Salin `.env.example` menjadi `.env`, lalu isi koneksi database. Isi seluruh `BOOTSTRAP_ADMIN_*` dengan password minimal 12 karakter hanya untuk startup pertama. Gunakan nilai acak minimal 32 karakter untuk `SESSION_SECRET`.
3. Bangun asset dan jalankan server:

   ```powershell
   npm ci
   npm run build
   go run ./cmd/server
   ```

   Linux menggunakan perintah yang sama. Buka `http://localhost:8080`; health check tersedia di `GET /health`.

4. Setelah log `bootstrap_complete` muncul, hapus `BOOTSTRAP_ADMIN_PASSWORD` dari `.env`. Startup berikutnya tidak akan mengubah password atau role akun yang sudah ada.

Migration `Up` dijalankan otomatis dan tercatat pada tabel `goose_db_version`. Aplikasi tidak menjalankan migration `Down`. Jangan menjalankan rollback pada data production tanpa backup dan persetujuan eksplisit.

## Build dan test

```powershell
npm ci
npm run build
go test ./...
go vet ./...
go build ./cmd/server
```

Output executable adalah `server.exe` di Windows atau `server` di Linux bila `-o` tidak ditentukan. Jalankan dari root project agar direktori `migrations` dan `web` ditemukan.

## Konfigurasi production

- Set `APP_ENV=production`, URL HTTPS, dan `SESSION_SECRET` acak minimal 32 karakter.
- Letakkan aplikasi di belakang reverse proxy TLS; batasi akses database ke host aplikasi.
- Jalankan `npm ci && npm run build` pada build pipeline. `node_modules` tidak diperlukan saat runtime.
- Pastikan `storage` hanya dapat dibaca/ditulis oleh account service dan tidak dipublikasikan oleh web server.
- Jangan mengaktifkan variabel bootstrap setelah akun awal dibuat.

## Keputusan arsitektur

- Domain dibagi di `internal/modules`; wiring berada di `internal/router` dan `cmd/server`. Tidak ada endpoint atau tombol dummy.
- `database/sql` dan query berparameter digunakan langsung. Goose hanya mengelola versioning SQL migration, bukan ORM.
- Tabel `model_has_roles` dan `model_has_permissions` mengikuti pola polymorphic. Karena `model_id` kelak dapat menunjuk tipe selain User, foreign key umum ke `users` tidak valid; service wajib membatasi `model_type='User'` pada tahap saat ini.
- Health check sengaja menguji database dan mengembalikan `503` tanpa membocorkan detail SQL saat koneksi gagal.
- Password memakai Argon2id. `SESSION_SECRET` minimal 32 karakter digunakan untuk menandatangani token CSRF dan wajib di semua environment.

## Migration

- `00001_schema.sql`: 19 tabel wajib, foreign key, unique constraints, dan index untuk lookup/pagination. Semua timestamp memakai `DATETIME(3)`, PK memakai `BIGINT UNSIGNED`, dan tabel memakai InnoDB/utf8mb4.
- `00002_seed_rbac.sql`: lima role, 24 permission, assignment permission awal, serta lima setting sistem. Permission tidak menggantikan object-level authorization; super-admin tidak memperoleh bypass isi percakapan.

Tidak ada tabel tambahan pada Tahap 1 selain tabel versioning milik Goose (`goose_db_version`).

## API

`GET /health` mengembalikan envelope JSON konsisten:

```json
{"success":true,"message":"OK","data":{"status":"healthy","time":"..."},"meta":{}}
```

### Authentication API

- `POST /api/v1/auth/login` — body JSON `identity` dan `password`; menerima email atau employee code.
- `GET /api/v1/auth/me` — membutuhkan cookie session atau `Authorization: Bearer <token>`.
- `POST /api/v1/auth/refresh` — merotasi token lama. Untuk cookie auth, kirim header `X-CSRF-Token` dari cookie `company_chat_csrf`.
- `POST /api/v1/auth/logout` — revoke session aktif. Untuk cookie auth, kirim CSRF token.
- `GET /api/v1/auth/csrf` — menerbitkan CSRF token untuk klien web.

Web menggunakan cookie `company_chat_session` yang HttpOnly dan SameSite=Lax. Cookie ditandai Secure pada HTTPS/production. Klien Flutter memakai bearer token dari respons login/refresh dan tidak menyimpannya dalam web `localStorage`. Login dibatasi per identitas dan per IP melalui `LOGIN_RATE_*`.

Contoh login API:

```powershell
Invoke-RestMethod -Method Post -Uri http://localhost:8080/api/v1/auth/login -ContentType application/json -Body '{"identity":"admin@example.com","password":"your-password"}'
```

### Department API

- `GET /api/v1/departments` — daftar dan pencarian departemen.
- `POST /api/v1/departments` — membuat departemen (`departments.manage`).
- `PATCH /api/v1/departments/:id` — memperbarui data atau status.
- `DELETE /api/v1/departments/:id` — hanya dapat menghapus departemen tanpa staff.

UI tersedia di `/admin/departments`.

### Staff API

- `GET /api/v1/users` — cursor pagination, pencarian, dan filter.
- `POST /api/v1/users` — membuat akun tanpa registrasi publik.
- `GET /api/v1/users/:id` dan `PATCH /api/v1/users/:id`.
- `PATCH /api/v1/users/:id/status` — aktivasi atau deaktivasi akun.
- `POST /api/v1/users/:id/reset-password` — reset password Argon2id.

UI tersedia di `/admin/staff`. Deaktivasi dan reset password merevoke session lama. Assignment role selain `staff` membutuhkan `roles.manage`. Semua mutasi cookie-authenticated membutuhkan CSRF dan ditulis ke `audit_logs`.

### RBAC API

- `GET/POST /api/v1/roles` dan `PATCH /api/v1/roles/:id`.
- `GET/POST /api/v1/permissions`.
- `GET/PUT /api/v1/users/:id/permissions` untuk direct permission.

UI tersedia di `/admin/rbac`. Role `super_admin` dilindungi dari perubahan permission dan direct permission akun sendiri tidak dapat diubah untuk mencegah lockout. Middleware `RequirePermission` dan `RequireRole` melakukan pemeriksaan database; authorization isi percakapan tetap memerlukan object-level check pada tahap chat.

### Profile API

- `GET/PATCH /api/v1/profile`.
- `POST /api/v1/profile/password`.
- `GET /api/v1/profile/sessions` dan `DELETE /api/v1/profile/sessions/:id`.
- `POST/GET /api/v1/profile/avatar`.

UI tersedia di `/profile`. Avatar disimpan melalui abstraksi private local storage, menggunakan nama acak, validasi content type, ukuran maksimal 5 MB, dan hanya disajikan melalui endpoint terautentikasi. Mengubah password merevoke seluruh session selain session aktif.

Dashboard menampilkan staff/departemen terbaru dan aktivitas audit sesuai permission pengguna. Menu Staff, Departemen, RBAC, dan Profil diaktifkan sesuai permission yang dimiliki akun.

