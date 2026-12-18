# Panduan AI Agent — Aplikasi Mobile Staff MK Chat

## Tujuan

Buat aplikasi mobile untuk **staff/karyawan sebagai pengguna harian** MK Chat. Aplikasi membantu karyawan berkomunikasi, membaca pengumuman, dan melihat informasi kerja miliknya. Gunakan backend dan data yang sama dengan aplikasi web; jangan membuat sistem akun, chat, atau outlet yang terpisah.

Web tetap menjadi tempat pengelolaan perusahaan: staff, departemen, outlet, HRD, role dan permission, pengaturan, serta audit. Mobile berfokus pada pekerjaan staff sehari-hari. Jika pengguna mobile kebetulan memiliki role pengelola, tampilkan pengalaman staff saja; pekerjaan administrasi dilakukan melalui web.

## Pengguna dan bahasa

- Pengguna utama: karyawan dengan role `staff`.
- Gunakan Bahasa Indonesia yang singkat, jelas, dan ramah.
- Nama perusahaan, logo, dan suara notifikasi mengikuti pengaturan aplikasi dari backend.
- Tampilkan data sesuai hak akses dan keanggotaan dari server. Jangan menentukan izin hanya dari tampilan atau nama role.

## Navigasi mobile yang disarankan

1. **Beranda** — ringkasan pesan belum dibaca, percakapan, outlet penugasan, dan akses cepat.
2. **Chat** — tab Percakapan, Grup, dan Kontak.
3. **Pengumuman** — pengumuman umum serta pengumuman outlet yang dapat dibaca pengguna.
4. **Tersimpan** — pesan yang diberi bintang oleh pengguna.
5. **Profil** — data diri, foto profil, dan perangkat/sesi aktif.

Jumlah tab boleh disederhanakan menurut ukuran layar, tetapi tujuan tersebut harus tetap mudah ditemukan. Prioritaskan layar chat; admin web tidak perlu disalin ke mobile.

## Pengalaman Chat

- Daftar **Percakapan** menampilkan chat pribadi dan grup yang sudah diikuti, diurutkan dari aktivitas terbaru. Tampilkan jumlah pesan belum dibaca per percakapan dan totalnya pada navigasi Chat.
- **Kontak** menampilkan karyawan aktif yang belum pernah diajak chat. Pengguna dapat mencari nama atau kode pegawai dan memulai percakapan pribadi.
- **Grup** menampilkan grup yang diikuti. Staff dapat membuat grup biasa, memilih anggota, dan mengelola grup jika ia pemilik/admin grup. Grup maksimal 100 anggota termasuk pembuat. Pemilihan anggota harus nyaman untuk daftar besar: tampilkan beberapa orang awal, pencarian, pilihan ganda, dan ringkasan yang sudah dipilih.
- Buka percakapan pada pesan terbaru. Muat riwayat **50 pesan per permintaan** dan ambil pesan lama saat pengguna menggulir ke atas. Pertahankan posisi baca setelah pesan lama ditambahkan.
- Dukung pesan teks, emoji, foto, dan file. Foto dikompresi sebelum unggah jika hasilnya lebih kecil. Batas unggah saat ini 20 MB. Foto dan PDF dapat dipratinjau; dokumen lain diunduh.
- Pesan dapat dibalas, disalin, diteruskan jika didukung jenis pesannya, diberi bintang, dan disematkan. Edit pesan teks milik sendiri hanya dalam **2 menit** sejak dikirim. Jangan tampilkan aksi yang tidak didukung untuk lampiran.
- Pada chat pribadi, satu centang berarti pesan tersimpan di server dan dua centang berarti penerima sudah membaca. Tampilkan status online/offline rekan kerja.
- Pesan masuk memperbarui angka belum dibaca, judul/notifikasi, dan suara sesuai pengaturan. Sinkronkan ulang setelah aplikasi kembali aktif atau koneksi tersambung.
- Detail percakapan memakai panel/halaman info: foto dan identitas rekan kerja atau info grup, anggota grup, serta tab Media, Tautan, dan Dokumen. Foto pengirim tampil pada pesan masuk di grup bila tersedia.

## Pengumuman dan outlet

- Staff membaca pengumuman terbit untuk **semua outlet** dan untuk outlet tempat ia menjadi anggota. Satu pengguna dapat ditugaskan ke lebih dari satu outlet.
- Pengumuman outlet lain, draf, dan pengumuman yang belum terbit tidak boleh ditampilkan. Server adalah sumber keputusan akses.
- Pengumuman resmi berbeda dari chat grup. Tampilkan tujuan outlet dan tanggal terbit agar konteksnya jelas.

## Profil dan beranda

- Beranda staff menampilkan informasi pribadi yang relevan: pesan belum dibaca, jumlah percakapan, outlet penugasan, dan pintasan. Jangan tampilkan statistik administrasi seperti staff terbaru atau audit log.
- Profil menampilkan nama, kode pegawai, departemen, jabatan, foto, dan perangkat/sesi aktif. Staff dapat mengganti foto profil serta mengelola sesi miliknya sesuai API yang tersedia.
- Gunakan foto profil pengguna lain pada kontak, daftar chat, header, dan pesan grup. Jika foto tidak ada, tampilkan inisial.

## Backend dan keamanan

- Backend saat ini adalah aplikasi Go dengan MariaDB. API berada di `/api/v1`; WebSocket chat berada di `/api/v1/chat/ws`.
- Mobile menggunakan **bearer token** dari login/refresh, bukan cookie web. Simpan token di penyimpanan aman perangkat. Jangan menaruh token di URL WebSocket, log, atau penyimpanan biasa. Periksa kontrak autentikasi backend sebelum memilih pustaka WebSocket mobile; backend mengharapkan header `Authorization: Bearer ...`.
- API login menerima `identity` (email atau kode pegawai) dan `password`. Gunakan `/api/v1/auth/me` untuk identitas sesi. Rotasi token melalui `/api/v1/auth/refresh`; logout harus merevoke sesi.
- Server memeriksa keanggotaan percakapan untuk riwayat, pengiriman pesan, dan lampiran. Klien tetap harus menangani respons 401/403/404 dengan jelas.
- Isi pesan disimpan terenkripsi AES-256-GCM di server; lampiran juga disimpan terenkripsi. Ini adalah enkripsi penyimpanan, **bukan** end-to-end encryption. Gunakan HTTPS/WSS saat aplikasi diakses melalui jaringan.
- Jangan menebak fitur dari skema database atau tampilan web. Gunakan endpoint yang benar-benar tersedia dan dokumentasikan jika memerlukan endpoint baru.

## Acuan API awal

| Kebutuhan | Endpoint utama |
| --- | --- |
| Login, identitas, refresh, logout | `/api/v1/auth/login`, `/api/v1/auth/me`, `/api/v1/auth/refresh`, `/api/v1/auth/logout` |
| Kontak dan daftar percakapan | `/api/v1/chat/people`, `/api/v1/chat/conversations` |
| Riwayat dan status belum dibaca | `/api/v1/chat/conversations/:id/messages`, `/api/v1/chat/unread` |
| Realtime dan pemulihan notifikasi | `/api/v1/chat/ws`, `/api/v1/chat/notifications` |
| Membuat chat pribadi atau grup | `/api/v1/chat/direct`, `/api/v1/chat/groups` |
| Info grup dan anggota | `/api/v1/chat/groups/:id`, `/api/v1/chat/groups/:id/members/batch` |
| Media, tautan, dokumen percakapan | `/api/v1/chat/conversations/:id/shared` |
| Unggah dan buka lampiran | `/api/v1/chat/attachments`, `/api/v1/chat/attachments/:id` |
| Bookmark | `/api/v1/chat/bookmarks` |
| Pengumuman | `/api/v1/announcements/meta`, `/api/v1/announcements` |
| Profil dan foto | `/api/v1/profile`, `/api/v1/profile/avatar` |

Lihat `README.md` dan implementasi route di `internal/router/router.go` untuk payload, izin, dan perubahan terbaru. Beberapa aksi pesan dikirim melalui WebSocket; ikuti format pesan dan mekanisme retry yang dipakai backend. Jangan menganggap semua endpoint web berbasis cookie memerlukan CSRF pada klien bearer; verifikasi middleware masing-masing route.

## Prinsip UI/UX

- Gunakan nuansa oranye MK Chat dengan kontras yang nyaman. Teks pesan harus mudah dibaca dan lebar gelembung tidak memenuhi seluruh layar.
- Optimalkan untuk layar ponsel, sentuhan satu tangan, keyboard, dan koneksi yang tidak stabil. Tampilkan status memuat, gagal, coba lagi, serta progres unggah.
- Tampilkan aksi sesuai konteks dan izin; prioritaskan chat, pengumuman, dan profil. Hindari membawa menu administrasi web ke aplikasi staff.
- Jangan menampilkan ratusan kontak atau anggota sekaligus di satu layar. Gunakan pencarian, batas hasil, serta pemuatan bertahap.
- Pesan yang sudah dibaca, angka belum dibaca, dan status online harus bersumber dari server/realtime agar konsisten antar perangkat.

## Kriteria hasil untuk agent AI

Desain dan implementasi mobile harus mengikuti perilaku backend yang sudah ada, memiliki alur login hingga chat yang lengkap, dan menjaga batas akses tiap pengguna. Saat menemukan kebutuhan yang belum didukung API, tulis kebutuhan endpoint secara eksplisit sebelum merancang perilaku seolah fitur tersebut sudah tersedia. Fokus akhir: staff dapat memahami informasi penting dan berkomunikasi dengan cepat tanpa melihat kompleksitas administrasi perusahaan.
