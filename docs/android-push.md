# Notifikasi Android

## Konfigurasi backend

Simpan service-account JSON di luar repository dan direktori web. File ini hanya
untuk backend Go, jangan dimasukkan ke Flutter, APK, Git atau dikirim lewat API.
Contoh `.env` pada server Linux:

```dotenv
PUSH_ENABLED=true
FIREBASE_PROJECT_ID=chat-mannakampus
FIREBASE_CREDENTIALS_FILE=/etc/mk_chat/firebase-admin.json
```

Berikan akses baca file hanya kepada akun yang menjalankan backend, misalnya
permission `600` dengan pemilik akun service. Aktifkan **Firebase Cloud Messaging
API (HTTP v1)** pada project Firebase tersebut. Restart backend setelah
konfigurasi dan deploy kode terbaru. Migrasi `00008_push_notifications.sql`
dijalankan otomatis oleh server saat startup seperti migrasi lainnya.

`PUSH_ENABLED=false` mematikan pengiriman dan endpoint pendaftaran. Login dan
chat tetap berjalan. Jika diaktifkan tetapi file kredensial salah, startup gagal
agar kesalahan konfigurasi terlihat.

Implementasi memakai Firebase Admin Go `/v4` versi 4.18 untuk mempertahankan
kompatibilitas modul Go 1.25. Flutter memakai API registration token yang masih
tersedia pada Firebase Messaging 17.2; migrasi ke Firebase Installation ID perlu
dilakukan bersama pada backend dan Android.

## Android

Konfigurasi project Android sudah tersedia pada `google-services.json` dan
`lib/firebase_options.dart`. Identitas Firebase Android harus sama dengan
`applicationId` aplikasi. Tidak perlu Firebase Authentication; login tetap
menggunakan session API MK Chat.

Jalankan pada HP Android atau emulator dengan Google Play Services:

```powershell
flutter run
# APK release, konfigurasi API produksi sudah menjadi default:
flutter build apk --release
```

Firebase hanya diinisialisasi pada Android. Chrome tetap bisa dipakai untuk
menguji aplikasi, tetapi push web belum diimplementasikan. Plugin notifikasi
memerlukan compile SDK 37, Java 17, dan core-library desugaring.

## Alur dan endpoint

Setelah login, Android meminta izin notifikasi, memperoleh token FCM, lalu:

```http
PUT /api/v1/push/devices
Authorization: Bearer <access_token>
Content-Type: application/json

{"device_id":"<UUID v4 instalasi>","platform":"android","token":"<token FCM>"}
```

ID instalasi disimpan di secure storage. Token diperbarui jika berubah. Token
diikat ke user dan sesi yang mengirim request; client tidak menentukan user ID.
Maksimum 10 perangkat per staff. Refresh sesi memindahkan ikatan perangkat dan
antrean ke sesi pengganti dalam transaksi yang sama. Logout/revokasi/kedaluwarsa
sesi menghentikan pengiriman berikutnya. Payload yang telanjur dikirim ke FCM
sebelum logout dapat tetap tampil sebagai notifikasi umum.

Pesan yang berhasil disimpan memicu antrean SQL dengan kunci unik per pesan dan
perangkat. Worker memeriksa kembali sesi, status staff, keanggotaan, mute, dan
status baca sebelum mengirim. Pengirim tidak mendapatkan notifikasinya sendiri.
Worker memakai lease, timeout, maksimum 5 percobaan dan menghapus token yang
sudah tidak terdaftar. Payload hanya berisi teks umum dan ID numerik untuk
navigasi, tanpa isi chat, nama staff atau token API.

Di background/terminated, Android menampilkan notification payload dari FCM.
Di foreground, aplikasi menampilkan notifikasi lokal, kecuali percakapan itu
sedang terbuka. Tap memeriksa akun penerima dan daftar percakapan melalui API
sebelum membuka chat. History tetap diambil menggunakan bearer authentication.

Antrean mengurangi duplikasi retry pesan, tetapi bukan jaminan exactly-once:
jika worker mati sesudah FCM menerima pesan dan sebelum SQL menandai selesai,
pengiriman bisa berulang. Android memakai tag per percakapan dan deduplikasi
foreground. Jika proses mati/gagal SQL setelah chat commit tetapi sebelum
enqueue, notifikasi bisa terlewat; pesan tetap tersedia melalui API/websocket.
FCM juga tidak menjamin pengiriman, misalnya jika aplikasi di-force-stop.

## Uji pada perangkat

1. Deploy backend dan atur kredensial pada server produksi. Pengaturan `.env`
   lokal tidak otomatis mengubah server `chat.mannakampus.co.id`.
2. Install APK terbaru, login sebagai staff B, dan izinkan notifikasi.
3. Kirim pesan ke B dari akun A melalui web/perangkat lain.
4. Uji ketika B di dashboard, di percakapan tersebut, di background dan ketika
   aplikasi ditutup biasa. Tap notifikasi harus membuka percakapan yang benar.
5. Logout B lalu kirim pesan baru: backend tidak mengirim ke sesi yang dicabut.
6. Uji penolakan izin, sesi berakhir, refresh token dan pergantian akun.

Pengujian otomatis menggunakan sender palsu, bukan mengirim ke perangkat staff.
Pengiriman end-to-end memerlukan token perangkat dan kredensial di server tujuan.
