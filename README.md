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

2. Salin `.env.example` menjadi `.env`, lalu isi koneksi database. Isi seluruh `BOOTSTRAP_ADMIN_*` dengan password minimal 12 karakter hanya untuk startup pertama. Gunakan nilai acak minimal 32 karakter untuk `SESSION_SECRET`. Isi `CHAT_ENCRYPTION_KEY` dengan kunci acak 32 byte yang di-encode base64, misalnya hasil `node -e "console.log(require('crypto').randomBytes(32).toString('base64'))"`. Simpan salinannya di tempat aman; kehilangan kunci membuat pesan terenkripsi tidak bisa dibaca.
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

### Undangan staff

Admin membuat staff melalui menu Staff dengan password awal dikosongkan. Akun tersebut menunggu aktivasi dan tidak dapat login. Tombol tautan pada baris staff menghasilkan undangan sekali pakai yang berlaku 24 jam. Admin menyalin tautan dan membagikannya kepada staff; pembuatan undangan baru membatalkan tautan sebelumnya. Staff memasukkan kode pegawai dan membuat password di halaman aktivasi. Akun yang sudah aktif tidak dapat diberi undangan aktivasi ulang; gunakan reset password bila diperlukan. Atur `APP_BASE_URL` ke alamat HTTPS yang dapat diakses staff agar tautan yang disalin benar.
Email staff boleh dikosongkan dan ditambahkan kemudian oleh admin. Staff tanpa email login menggunakan kode pegawai.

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

## Chat pribadi dan WebSocket

Buka `/chat` dari menu Chat. Cari nama/kode pegawai aktif, pilih pegawai, lalu kirim pesan. Riwayat dimuat 50 pesan per halaman; daftar menampilkan percakapan dan grup milik pengguna, diurutkan berdasarkan aktivitas terbaru dan direktori menampilkan seluruh pegawai aktif selain pengguna sendiri. Percakapan langsung menggunakan kunci pasangan unik sehingga tidak terduplikasi ketika kedua pegawai memulai chat bersamaan.

- `GET /api/v1/chat/people?q=...`: direktori pegawai aktif (tanpa membutuhkan permission administrasi staff).
- `GET /api/v1/chat/conversations`: daftar percakapan milik pengguna.
- `POST /api/v1/chat/direct`: JSON `{"user_id":2}`; cookie auth membutuhkan header CSRF.
- `GET /api/v1/chat/conversations/:id/messages?before_id=123`: riwayat terbaru dahulu, maksimal 50 pesan.
- `GET /api/v1/chat/ws`: upgrade WebSocket, autentikasi cookie atau bearer header (bukan token di URL). Browser wajib mengirim Origin yang sesuai host atau `APP_BASE_URL`.

Kirim frame JSON `{"conversation_id":1,"client_message_id":"68ed7536-755c-491e-95cf-e1a42adebb72","body":"Halo"}`. Server mengirim `{"type":"message.created","message":{...}}` ke seluruh koneksi kedua anggota **setelah transaksi commit**. Frame ini juga merupakan acknowledgment untuk pengirim. Retry harus memakai UUID dan isi yang sama; UUID yang digunakan ulang untuk percakapan/isi berbeda ditolak. Kegagalan menghasilkan `message.error` dengan `client_message_id`. Pesan maksimal 4.000 karakter Unicode.

Satu reader dan satu writer goroutine per koneksi; antrean writer dibatasi 64 event, maksimal 8 koneksi per akun, dan pengiriman dibatasi burst 20 / berkelanjutan 5 pesan per detik per koneksi. Klien lambat diputus agar tidak menahan klien lain. Ada ping/pong, deadline, pemeriksaan session berkala dan setiap pengiriman, serta penutupan socket saat shutdown. Hak baca/kirim diperiksa berdasarkan keanggotaan aktif, termasuk untuk super-admin.

Browser menggunakan reconnect dengan exponential backoff/jitter, memuat ulang riwayat terbaru, dan retry idempoten untuk pesan belum terkonfirmasi. Antrean pesan hanya berada di memori tab, bukan penyimpanan permanen; jangan menutup tab ketika pesan masih menunggu konfirmasi. Pesan tersimpan tetap dapat dimuat melalui riwayat dan pagination setelah offline.

Hub real-time saat ini **satu proses server**. Untuk beberapa instance, tambahkan broker pub/sub bersama agar event menjangkau koneksi pada instance lain. Reverse proxy harus meneruskan header Upgrade/Connection dan memberi idle timeout lebih panjang dari interval ping 25 detik. Jalankan HTTPS/WSS di production.

Verifikasi manual: login dua akun berbeda di dua profil browser, mulai chat, kirim pesan dua arah, putus/sambungkan jaringan, dan periksa bahwa retry tidak menggandakan pesan. Akun ketiga tidak boleh membaca riwayat atau mengirim ke ID percakapan tersebut.


### Aksi pesan

Menu titik tiga pada pesan menyediakan Balas, Salin, Teruskan, Bintang, Pin, dan Edit (khusus pengirim, kurang dari 2 menit). Balasan menyimpan referensi pesan dalam percakapan yang sama. Teruskan memilih pengguna aktif dan menyalin isi pesan melalui server dengan penanda Diteruskan. Bintang bersifat pribadi; pin terlihat oleh kedua peserta. Daftar bintang dan pin tersedia melalui ikon pada header percakapan.

- `GET /api/v1/chat/conversations/:id/saved`: pesan berbintang milik pengguna dan pesan yang disematkan pada percakapan.
- `PUT /api/v1/chat/conversations/:id/messages/:messageID/flags/:kind`: kind `star` atau `pin`, body `{"enabled":true}`.
- `POST /api/v1/chat/conversations/:id/messages/:messageID/forward`: body `{"user_id":2,"client_message_id":"UUID"}`; server memeriksa akses pesan asal dan penerima.
- Frame kirim WebSocket menerima `reply_to_message_id` opsional. Event `message.flags` memperbarui bintang/pin tanpa notifikasi pesan baru.

Migrasi `00003_message_forwarding.sql` menambahkan kolom `messages.is_forwarded` dan dijalankan otomatis saat server dimulai. Restart server setelah memperbarui kode. Jalankan `npm run test:chat` untuk tes JavaScript dan `go test ./...` untuk tes server.

Notifikasi berjalan pada seluruh halaman setelah login. Status judul tab, penanda pesan yang sudah diproses, dan aktivasi audio disimpan di sessionStorage per pengguna/tab agar bertahan saat berpindah menu. `GET /api/v1/chat/notifications` menetapkan cursor awal; `?after_id=ID` mengambil maksimal 100 pesan masuk sejak cursor untuk memulihkan event yang terlewat saat navigasi/reconnect. Suara memakai chat-notification.mp3 dan tetap mengikuti izin autoplay browser.

Badge pesan belum dibaca di kartu percakapan menggunakan `GET /api/v1/chat/unread`. Status baca disimpan pada `conversation_members.last_read_message_id` melalui `POST /api/v1/chat/conversations/:id/read` dengan `last_message_id` dari riwayat yang benar-benar dimuat. Pesan sendiri tidak dihitung, marker tidak bisa mundur, dan event `conversation.read` menyelaraskan perangkat milik pengguna yang sama. Tidak memerlukan migrasi tambahan.

### Grup

Menu Grup membuka `/chat?view=groups`. Gunakan Buat grup, isi nama dan deskripsi opsional, lalu pilih minimal satu pengguna lain. Grup maksimal 100 anggota termasuk pembuat. Pembuat menjadi pemilik; pemilik/admin dapat mengubah info, menambah, dan mengeluarkan anggota. Setiap anggota bisa keluar. Jika pemilik keluar, anggota yang bergabung paling awal otomatis menjadi pemilik.

Pesan grup menampilkan nama pengirim dan mendukung balasan, edit 2 menit, salin, teruskan, bintang pribadi, pin bersama, notifikasi suara, dan badge belum dibaca. Grup dapat menjadi tujuan penerusan pesan. Anggota baru bisa membaca riwayat grup; marker baca awal diatur ke pesan terakhir agar riwayat lama tidak menambah badge baru. Semua akses memerlukan keanggotaan aktif. Pengguna yang dikeluarkan tidak menerima pesan berikutnya. Pemeriksaan keanggotaan saat mutasi pesan dan perubahan anggota diserialkan dengan lock percakapan.

- `POST /api/v1/chat/groups`: `{name,description,member_ids}`, memerlukan `groups.create`.
- `GET /api/v1/chat/groups/:id`: info, peran sendiri, dan daftar anggota.
- `PATCH /api/v1/chat/groups/:id`: `{name,description}`.
- `POST /api/v1/chat/groups/:id/add` atau `/remove`: `{user_id}`. Perubahan info/anggota memerlukan `groups.manage_own` serta peran pemilik/admin di grup tersebut.
- `POST /api/v1/chat/groups/:id/leave`: keluar dari grup.
- Event `conversation.changed` menyelaraskan daftar dan info grup untuk seluruh anggota yang terdampak.

Menggunakan tabel conversations/conversation_members yang sudah ada; tidak membutuhkan migrasi tambahan. Restart server dan jalankan build aset setelah memperbarui kode.

### Status baca chat pribadi

Centang satu abu-abu berarti pesan tersimpan di server. Centang dua biru berarti penerima telah membaca pesan tersebut. `GET /api/v1/chat/conversations/:id/receipts` mengembalikan marker baca lawan bicara dan hanya dapat diakses peserta chat DIRECT. Event `conversation.read` menyertakan `sender_id` pembaca serta batas ID pesan; untuk chat pribadi event dikirim ke kedua peserta, sedangkan grup tetap menyelaraskan badge milik pembaca saja. Marker bersifat monoton dan dipulihkan saat membuka riwayat/reconnect. Panel pesan tersimpan yang menyembunyikan timeline tidak menandai pesan masuk sebagai dibaca. Tidak memerlukan migrasi tambahan.

### Bookmark lintas percakapan

Halaman `/bookmarks` menampilkan pesan berbintang pribadi dari seluruh chat DIRECT dan GROUP yang masih dapat diakses pengguna. Menu Bookmark tersedia di sidebar dan menu Simpan pada navigasi ponsel. Pencarian mencakup isi, pengirim, dan nama percakapan; filter tersedia untuk Semua, Pribadi, dan Grup. Pesan dapat disalin, dihapus bintangnya, atau dibuka percakapan asalnya melalui `/chat?conversation=ID`. Menghapus bintang tidak menghapus pesan asli.

`GET /api/v1/chat/bookmarks?q=...&kind=GROUP&cursor=...` mengembalikan 50 bookmark per halaman, diurutkan dari waktu penyimpanan terbaru. Cursor menyimpan pasangan waktu penyimpanan dan ID pesan untuk pagination stabil. Hasil dibatasi pada bookmark pengguna terautentikasi, pesan yang belum dihapus, dan keanggotaan yang masih aktif. Data diperbarui saat menerima perubahan bintang/pesan/keanggotaan, saat koneksi tersambung kembali, atau halaman difokuskan. Memakai tabel `message_bookmarks` yang sudah ada tanpa migrasi tambahan.

## Pengumuman multi-outlet

Migrasi `00004_outlet_announcements.sql` menambahkan outlet, keanggotaan outlet, tujuan pengumuman, serta role `hrd_pusat`. Pengumuman dengan `outlet_id=null` ditujukan ke semua karyawan. Pengumuman outlet hanya dapat dibaca anggota outlet tersebut ketika sudah terbit. Seorang karyawan dapat menjadi anggota beberapa outlet. Outlet nonaktif menyembunyikan pengumuman lokal dari karyawan.

- Super-admin dan HRD pusat dapat membuat pengumuman umum maupun memilih outlet mana pun, membaca draf lintas outlet, dan mengelola outlet/penugasannya.
- HRD outlet menggunakan role `hrd`, harus ditandai sebagai HRD penanggung jawab pada outlet yang bersangkutan, dan membutuhkan izin membuat/menerbitkan pengumuman. Ia tidak dapat mengubah tujuan ke outlet lain atau mengambil alih pengumuman umum/outlet lain.
- Karyawan membaca pengumuman umum serta pengumuman terbit di outletnya; tidak dapat membaca draf.
- Untuk menjaga batas antar outlet, migrasi memindahkan izin administrasi global `users.view`, `users.create`, `users.update`, dan `departments.manage` dari role `hrd` ke role `hrd_pusat`. Penugasan outlet hanya boleh dilakukan pemegang `outlets.manage` (default super-admin, admin IT, HRD pusat). Perubahan role tetap membutuhkan `roles.manage`.

Langkah awal: restart server, masuk sebagai super-admin, tetapkan role HRD pusat untuk petugas pusat dan HRD untuk petugas outlet di menu Staff. Buka Pengumuman > Outlet, buat outlet, tambahkan anggota, lalu centang HRD penanggung jawab pada akun HRD yang sesuai. Tidak ada outlet atau keanggotaan yang ditebak dari data lama. HRD yang belum ditugaskan mendapatkan penjelasan pada halaman Pengumuman.

Halaman `/announcements` mendukung pencarian, filter outlet/status, detail, simpan draf, terbitkan, edit, dan tarik kembali ke draf. Halaman `/admin/outlets` mengelola outlet dan penugasan anggota. Semua isi pengumuman berupa teks biasa. Mutasi ditulis ke audit log; akses tujuan diperiksa di server dalam transaksi, termasuk scope lama dan baru saat edit.

API: `GET /api/v1/announcements/meta`, `GET/POST /api/v1/announcements`, `GET/PATCH /api/v1/announcements/:id`, `GET/POST /api/v1/outlets`, `PATCH /api/v1/outlets/:id`, `GET /api/v1/outlets/people`, `GET/PUT /api/v1/outlets/:id/members`, `DELETE /api/v1/outlets/:id/members/:userID`.

Verifikasi: `npm run test:announcements` dan `go test ./...`. Tes integrasi opt-in `MKCHAT_ANN_INTEGRATION=1 go test ./internal/modules/announcements -run TestAnnouncementOutletIsolationIntegration -v` menggunakan koneksi MariaDB lokal dari environment/.env, membuat database sementara dengan prefix `mkchat_ann_test_`, menjalankan seluruh migrasi, menguji isolasi antar outlet/draf/publikasi/penugasan dan audit, lalu menghapus database sementara tersebut. Database aplikasi tidak dipakai untuk fixture pengujian.

### CRUD outlet

Halaman `/admin/outlets` tersedia dari menu Administrasi > Outlet bagi akun dengan `outlets.manage`. Mendukung tambah, pencarian, filter aktif/nonaktif, edit nama/alamat/status, penugasan anggota/HRD, dan hapus outlet. `DELETE /api/v1/outlets/:id` hanya menghapus outlet yang tidak mempunyai anggota maupun pengumuman; outlet yang masih dipakai mengembalikan 409 dan dapat dinonaktifkan untuk menjaga riwayat. Penghapusan, penugasan, dan pembuatan pengumuman menggunakan lock outlet agar data yang mulai dipakai tidak terhapus ketika permintaan berjalan bersamaan. Penghapusan tercatat di audit log. Menu Outlet dirender langsung oleh server berdasarkan izin pengguna agar tidak muncul terlambat saat berpindah halaman. `GET /api/v1/navigation` tetap menyediakan izin pengelolaan outlet untuk formulir Staff. Tidak membutuhkan migrasi tambahan di luar migrasi multi-outlet.

### Beberapa outlet per staff

Halaman Staff menampilkan label outlet di setiap baris. Form tambah/edit menyediakan checkbox beberapa outlet bagi akun dengan `outlets.manage`. Pengaturan penanggung jawab HRD tetap dilakukan pada menu Outlet; edit staff mempertahankan flag HRD pada outlet yang masih dipilih. Outlet nonaktif yang sudah ditugaskan tetap ditampilkan dan dapat dipertahankan atau dilepas, tetapi tidak dapat ditambahkan sebagai penugasan baru.

`POST /api/v1/users` dan `PATCH /api/v1/users/:id` menerima `outlet_ids` opsional. Tidak menyertakan field ini mempertahankan penugasan lama; array kosong melepas seluruh penugasan. Mengirim field tersebut memerlukan `outlets.manage` selain izin tambah/edit staff. Perubahan profil dan penugasan disimpan dalam satu transaksi; outlet tidak valid membatalkan seluruh perubahan. Respons daftar/detail user menyertakan array `outlets` dengan ID, nama, status aktif, dan flag HRD. Tidak membutuhkan migrasi tambahan. Tes UI: `npm run test:staff`; cakupan MariaDB untuk multi-outlet, rollback, HRD, outlet nonaktif, dan field yang dihilangkan tergabung dalam tes integrasi multi-outlet.

## Audit Log

Halaman `/admin/audit` tersedia untuk akun dengan izin `audit_logs.view`. Riwayat dapat dicari berdasarkan pelaku atau tindakan, difilter menurut jenis dan rentang tanggal, serta dibuka detailnya. API `GET /api/v1/audit` memakai paginasi cursor 30 entri. Pencatatan mencakup perubahan akun, izin, departemen, outlet, pengumuman, profil, perangkat, pengaturan, dan pengelolaan grup. Login berhasil/gagal dan logout juga tercatat; password dan isi pesan tidak disimpan di metadata audit.

## Dashboard berdasarkan akses

Akun Staff mendapat dashboard kerja berisi jumlah percakapan sendiri, pesan belum dibaca, outlet aktif penugasan, dan akses cepat ke chat, pengumuman, bookmark, serta profil. Akun dengan izin pengelolaan (misalnya Manager, HRD Pusat, Super Admin, dan Admin IT) mendapat dashboard pengelolaan. Kartu dan daftar staff, departemen, serta audit hanya dirender jika izin terkait tersedia.

## Enkripsi pesan chat

Isi pesan baru dienkripsi dengan AES-256-GCM sebelum disimpan di `messages.body`. Nonce acak dibuat untuk setiap penyimpanan dan ID percakapan dipakai sebagai data autentikasi. Format tersimpan diawali `enc:v1:`. Saat startup, aplikasi memverifikasi ciphertext yang ada dan mengenkripsi pesan lama yang masih berupa teks biasa; startup gagal jika `CHAT_ENCRYPTION_KEY` tidak ada atau berbeda dari kunci yang dipakai sebelumnya. Pertahankan kunci yang sama saat memindahkan database atau memulihkan backup. Pencarian isi bookmark dilakukan aplikasi setelah dekripsi karena ciphertext tidak dapat dicari dengan SQL `LIKE`. Enkripsi database ini bukan enkripsi end-to-end; tetap gunakan HTTPS saat aplikasi diakses melalui jaringan.
