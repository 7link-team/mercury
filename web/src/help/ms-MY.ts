import * as s from "./samples";
import { a, b, c, type HelpContent } from "./types";

const content: HelpContent = {
  locale: "ms-MY",
  ui: {
    title: "Pusat bantuan",
    tagline: "Cara menjalankan 7link Khidmat pelanggan, menyambungkan platform anda kepadanya, dan menggunakannya daripada setiap klien.",
    brand: "7link Khidmat pelanggan",
    language: "Bahasa",
    contents: "Menu",
    openApp: "Buka aplikasi sokongan",
    console: "Konsol operasi",
    apiReference: "Rujukan API",
    skip: "Langkau ke kandungan",
    copy: "Salin",
    copied: "Disalin",
    copyFailed: "Gagal menyalin, pilih teks secara manual",
    copyLabel: "Salin kod {lang}",
    note: "Nota",
    warning: "Amaran",
    backToTop: "Kembali ke atas",
    onThisPage: "Dalam halaman ini",
    previous: "Sebelumnya",
    next: "Seterusnya",
    releaseLabel: "Keluaran {version}: nota keluaran",
    releasePublished: "Versi {version}, diterbitkan pada {date} (UTC).",
    releaseFilesElsewhere: "Versi {version}. Muat turunnya ada di halaman keluaran.",
    releaseDevelopment: "Ini binaan pembangunan ({version}). Versi yang dikeluarkan dan muat turunnya disenaraikan di semua keluaran.",
    releaseNotes: "Nota keluaran",
    releaseAll: "Semua keluaran",
    releaseImage: "Imej pelayan",
    releaseFile: "Fail",
    releaseSize: "Saiz",
    releaseChecksums: "Semak setiap muat turun dengan SHA256SUMS daripada keluaran yang sama.",
  },
  groups: [
    {
      id: "get-started",
      title: "Bermula",
      articles: [
        {
          id: "introduction",
          title: "Pengenalan",
          intro: [
            { type: "p", text: "7link Khidmat pelanggan (Mercury) ialah perkhidmatan sokongan pelanggan berbilang penyewa untuk pasaran dalam talian dan aplikasi SaaS: sembang langsung dengan giliran ejen, tiket dengan penjejakan SLA, pangkalan pengetahuan, perbualan e-mel, pemberitahuan mudah alih dan panggilan suara pilihan. Perkhidmatan Go berjalan sebagai beberapa replika yang disokong oleh MySQL dan Redis." },
            { type: "p", text: "Menu disusun mengikut urutan keperluan anda: bermula, penempatan, integrasi backend perniagaan, SDK dan aplikasi klien, penggunaan harian, penyelenggaraan dan keselamatan, serta rujukan tetapan dan penegasan." },
          ],
          sections: [
            {
              id: "roles",
              title: "Peranan",
              blocks: [
                { type: "table", head: ["Peranan", "Siapa", "Tempat mereka bekerja"], rows: [
                  ["Pelawat (tetamu)", "Seseorang yang belum log masuk", ["Aplikasi sokongan (", c("/"), "), jika organisasi membenarkan sembang tanpa nama"]],
                  ["Pelanggan yang log masuk", "Pengguna platform anda, yang dihantar ke sokongan oleh backend anda", "Aplikasi sokongan, Web SDK, atau SDK Android dan iOS"],
                  ["Ahli peniaga", "Pada platform berbilang kedai, ahli sesebuah kedai yang menghubungi platform bagi pihak kedai tersebut", "Aplikasi sokongan, atau \"Hubungi sokongan platform\" dalam meja kerja peniaga"],
                  ["Ejen", "Kakitangan sesebuah organisasi yang menjawab perbualan", "Meja kerja ejen (Web atau desktop)"],
                  ["Pentadbir organisasi", "Pentadbir sesebuah organisasi", "Meja kerja (staf, giliran, syif, kapasiti) dan konsol untuk organisasi mereka sendiri"],
                  ["Pengendali platform", "Pentadbir organisasi pengendali", "Konsol untuk setiap organisasi, gambaran keseluruhan platform dan tetapan masa jalan"],
                ] },
              ],
            },
            {
              id: "tenants",
              title: "Organisasi (penyewa)",
              blocks: [
                { type: "p", text: "Setiap perbualan, ejen, giliran dan tetapan dimiliki oleh sesebuah organisasi, juga dipanggil penyewa, yang dikenal pasti dengan ID pendek seperti shop-7. Organisasi membentuk pokok sebarang kedalaman: platform, peniaga, ejensi, pejabat pengurusan hartanah atau apa-apa jenis yang anda namakan." },
                { type: "p", text: "Perniagaan tunggal hanya memerlukan satu organisasi. Pasaran dalam talian, sebagai contoh, biasanya dibahagikan begini:" },
                { type: "list", items: [
                  [b("Organisasi platform"), ": dikendalikan oleh pasukan platform itu sendiri. Pelanggan dan peniaga bertanya kepada platform di sini."],
                  [b("Organisasi kedai"), ": satu bagi setiap peniaga. Pelanggan yang bertanya kepada kedai bercakap dengan ejen kedai itu sendiri."],
                ] },
                { type: "p", text: "Organisasi dicipta secara automatik kali pertama penegasan bertandatangan backend anda menyebutnya. Induk melihat statistik anak langsungnya, tetapi tidak sekali-kali perbualan mereka, dan menyahdayakan induk menghentikan segala-galanya di bawahnya." },
              ],
            },
          ],
        },
        {
          id: "how-it-works",
          title: "Cara ia berfungsi",
          intro: [
            { type: "p", text: "Tiga pihak terlibat: orang itu (pelawat, pelanggan atau ejen) dalam klien, backend perniagaan anda, dan pelayan IM. Backend anda tidak pernah berkongsi kata laluan atau rahsia dengan IM: ia menandatangani penegasan berjangka pendek dengan kunci peribadinya sendiri, dan IM menyemaknya dengan kunci awam anda." },
          ],
          sections: [
            {
              id: "flow-customer",
              title: "Pelanggan meminta bantuan",
              blocks: [
                { type: "flow", label: "Aliran pelanggan", steps: [
                  { title: "Log masuk", detail: "Pelanggan log masuk ke platform anda" },
                  { title: "Backend anda", detail: "Menandatangani penegasan dan menghantarnya ke IM" },
                  { title: "IM", detail: "Mencipta organisasi, giliran dan orang itu jika baharu; memulangkan sesi dan kod sekali guna" },
                  { title: "Klien", detail: "Membuka halaman sokongan dengan #handoff=<code>, atau memberikan sesi kepada SDK" },
                  { title: "Giliran", detail: "Perbualan menunggu; bot menjawab dengan kedudukan dan jangkaan masa menunggu" },
                  { title: "Ejen", detail: "Mengambilnya dalam meja kerja dan membalas secara masa nyata" },
                ] },
              ],
            },
            {
              id: "flow-agent",
              title: "Ejen mula bekerja",
              blocks: [
                { type: "flow", label: "Aliran ejen", steps: [
                  { title: "Log masuk", detail: "Melalui platform anda (tanpa kata laluan IM), atau dengan akaun IM" },
                  { title: "Meja kerja", detail: "Mula terima sembang" },
                  { title: "Tugasan", detail: "Perbualan menunggu yang paling lama diberikan kepada ejen yang tersedia dan masih mempunyai kapasiti" },
                  { title: "Perbualan", detail: "Balas, lampirkan fail, panggil, pindahkan, cipta tiket" },
                  { title: "Tutup", detail: "Statistik dipaparkan dalam konsol" },
                ] },
              ],
            },
            {
              id: "clients-matrix",
              title: "Ringkasan klien",
              blocks: [
                { type: "table", head: ["Klien", "Digunakan oleh", "Cara integrasi", "Makluman ketika tiada"], rows: [
                  ["Halaman sokongan (Web, H5)", "Pelawat, pelanggan, peniaga, ejen", ["Buka alamat perkhidmatan; platform anda membukanya dengan ", c("#handoff=<code>")], "—"],
                  ["Web SDK", "Pelanggan, peniaga", [c("@sevenlink/support-sdk"), " (TypeScript) dalam antara muka anda sendiri"], "—"],
                  ["SDK Android", "Pelanggan, peniaga, ejen", "Pustaka Kotlin (AAR)", "FCM"],
                  ["SDK iOS", "Pelanggan, peniaga, ejen", ["Swift Package ", c("SevenLinkSupport")], "APNs, PushKit untuk panggilan"],
                  ["Desktop", "Ejen", "Aplikasi Electron di sekeliling meja kerja Web (Windows, macOS, Linux)", "—"],
                  ["Backend anda", "—", "REST dengan penegasan bertandatangan", "—"],
                ] },
              ],
            },
          ],
        },
        {
          id: "quick-start",
          title: "Mula pantas",
          intro: [
            { type: "p", text: "Cuba perkhidmatan ini pada komputer anda sendiri dalam kira-kira sepuluh minit. Anda memerlukan Go 1.26, Node.js 22 dan pangkalan data MySQL 8.4 yang kosong; Redis adalah pilihan." },
          ],
          sections: [
            {
              id: "quick-run",
              title: "Jalankannya",
              blocks: [
                { type: "code", sample: s.quickStart },
                { type: "p", text: "Pelayan mencipta jadual semasa bermula dan mencetak kod persediaan sekali guna dalam lognya." },
              ],
            },
            {
              id: "quick-first-chat",
              title: "Perbualan pertama",
              blocks: [
                { type: "steps", items: [
                  ["Buka ", c("/console"), " pada alamat Web yang dicetak oleh Vite, masukkan kod persediaan, organisasi anda dan pentadbir pertama."],
                  "Buka aplikasi sokongan dalam satu tetingkap dan log masuk sebagai pentadbir tersebut; pilih \"Mula terima sembang\".",
                  ["Dalam konsol, pada Tetapan giliran, hidupkan Pelawat tanpa nama jika anda menggunakan platform; tanpa platform, sesiapa sahaja boleh bersembang."],
                  ["Dalam tetingkap peribadi, buka ", c("/?tenant=<your organization ID>"), ", teruskan sebagai tetamu dan mulakan perbualan. Ia muncul dalam meja kerja."],
                ] },
                { type: "p", text: ["Seterusnya: ", a("Mulakan pelayan", "#server-start"), " untuk pengeluaran, dan ", a("Prinsip integrasi", "#integration-principle"), " untuk menyambungkan platform anda."] },
              ],
            },
          ],
        },
      ],
    },
    {
      id: "deployment",
      title: "Penempatan",
      articles: [
        {
          id: "server-start",
          title: "Mulakan pelayan",
          sections: [
            {
              id: "release-downloads",
              title: "Keluaran semasa dan muat turun",
              blocks: [{ type: "release" }],
            },
            {
              id: "start-images",
              title: "Imej siap bina",
              blocks: [
                { type: "p", text: [c("ghcr.io/7link-team/mercury-server"), " mengandungi API, titik akhir WebSocket, migrasi, tugas latar belakang dan halaman Web terbina dalam. Imej awam ini menyokong Linux amd64 dan arm64. Gunakan tag versi khusus daripada ", a("GitHub Releases", "https://github.com/7link-team/mercury/releases"), "."] },
                { type: "p", text: ["Ekstrak ", c("mercury-compose.tar.gz"), " daripada keluaran yang sama dan cipta ", c("deploy/im.env"), " dengan tetapan MySQL dan Redis luaran. Compose menjalankan ", c("im-a"), " dan ", c("im-b"), " di belakang ", c("nginx:1.28-alpine"), ". Kedua-dua replika berkongsi MySQL dan Redis. Satu pelayan memadai untuk permulaan pantas secara setempat."] },
                { type: "code", sample: s.composeStart },
              ],
            },
            {
              id: "start-binary",
              title: "Daripada kod sumber",
              blocks: [
                { type: "code", sample: s.runLocally },
                { type: "p", text: ["Untuk pembangunan setempat, jalankan ", c("npm run dev"), " dalam ", c("web"), " bersama perkhidmatan Go. Tetapkan ", c("IM_WEB=off"), " untuk menyahaktifkan halaman terbina dalam pada pelayan."] },
              ],
            },
            {
              id: "admin-bootstrap",
              title: "Pentadbir pertama",
              blocks: [
                { type: "p", text: "Dengan platform, pentadbir datang daripadanya: penegasan staf dengan role admin. Tanpa platform:" },
                { type: "steps", items: [
                  ["Buka ", c("/console"), ". Ia menawarkan borang persediaan sekali guna selagi belum ada pentadbir."],
                  "Masukkan kod persediaan daripada log pelayan (setiap replika mencetak kod yang sama), nama dan ID organisasi, serta nama pengguna dan kata laluan pentadbir.",
                  "Organisasi itu menjadi organisasi pengendali. Kod berhenti berfungsi sebaik sahaja pentadbir wujud.",
                ] },
                { type: "p", text: ["Untuk pemasangan berskrip, tetapkan ", c("IM_BOOTSTRAP_PASSWORD"), " kepada sekurang-kurangnya 12 bait dan jalankan:"] },
                { type: "code", sample: s.bootstrapAdmin },
              ],
            },
            {
              id: "start-health",
              title: "Semak bahawa ia berjalan",
              blocks: [
                { type: "list", items: [
                  [c("/livez"), ": proses sedang berjalan."],
                  [c("/readyz"), ": MySQL menjawab; 503 jika tidak. Pengimbang beban patut menggunakan yang ini."],
                  [c("/docs"), ": rujukan API (dimatikan dengan ", c("IM_API_DOCS=off"), ")."],
                ] },
              ],
            },
          ],
        },
        {
          id: "server-deploy",
          title: "Penempatan dan naik taraf",
          sections: [
            {
              id: "deploy-layout",
              title: "Susun atur pengeluaran",
              blocks: [
                { type: "code", sample: s.productionLayout("ms-MY") },
                { type: "list", items: [
                  ["Tamatkan HTTPS di ingress dan majukan ", c("/v1"), " dan ", c("/connection"), " pada asal yang sama, dengan mengekalkan ", c("Host"), " dan ", c("Origin"), " untuk WebSocket."],
                  ["Tambah julat ingress dan gerbang ke ", c("IM_TRUSTED_PROXY_CIDRS"), "."],
                  "Gunakan awalan Redis yang sama pada setiap replika dalam satu persekitaran dan awalan berbeza bagi setiap persekitaran.",
                  ["Gerbang menghantar pengepala keselamatan (dasar keselamatan kandungan, tiada pembingkaian, tiada penghiduan) dan menyembunyikan versinya. Bekas berjalan secara baca sahaja tanpa keistimewaan tambahan."],
                ] },
              ],
            },
            {
              id: "deploy-database",
              title: "Akaun pangkalan data dan TLS",
              blocks: [
                { type: "list", items: [
                  ["Berikan akaun penyajian (", c("IM_MYSQL_DSN"), ") hak data sahaja, dan letakkan akaun yang boleh mengubah jadual dalam ", c("IM_MIGRATE_DSN"), ". Migrasi masih berjalan secara automatik semasa bermula."],
                  ["Untuk RDS dengan CA peribadi, tetapkan ", c("IM_MYSQL_TLS_CA_FILE"), " dan gunakan nama hos daripada sijil. Dengan compose, tambah ", c("-f deploy/compose.rds-tls.yml"), " dan tetapkan ", c("IM_RDS_CA_FILE"), " pada hos."],
                ] },
              ],
            },
            {
              id: "deploy-upgrade",
              title: "Naik taraf",
              blocks: [
                { type: "steps", items: [
                  "Sandarkan MySQL.",
                  ["Tetapkan versi imej baharu dan jalankan ", c("docker compose -f deploy/compose.yml up --no-build -d --wait"), ". Replika bergilir-gilir membuat migrasi di bawah kunci pangkalan data."],
                  "Untuk berundur, pulihkan sandaran sebelum memulakan versi sebelumnya.",
                ] },
                { type: "code", sample: s.migrate },
                { type: "note", tone: "warning", text: ["Tempoh simpanan dihidupkan secara lalai: perbualan yang ditutup dipadam selepas 24 bulan dan alamat IP pelawat dikosongkan selepas 90 hari. Tetapkan ", c("IM_ARCHIVE_RETENTION_MONTHS=0"), " untuk menyimpan semuanya."] },
              ],
            },
          ],
        },
      ],
    },
    {
      id: "integration",
      title: "Integrasi backend perniagaan",
      articles: [
        {
          id: "integration-principle",
          title: "Prinsip integrasi",
          intro: [
            { type: "p", text: "Backend anda menjamin penggunanya sama seperti log masuk tunggal (OpenID Connect): ia menandatangani penegasan berjangka pendek dengan kunci peribadinya, dan IM mengesahkannya dengan kunci awam yang diterbitkan oleh backend anda. Tiada rahsia dikongsi, dan tiada apa-apa dikonfigurasikan bagi setiap kedai, giliran atau staf." },
          ],
          sections: [
            {
              id: "spring-prerequisites",
              title: "Keperluan",
              blocks: [
                { type: "list", items: [
                  "Sepasang kunci RSA (2048 bit atau lebih), atau kunci EC P-256 atau Ed25519, yang disimpan dalam pengurus rahsia anda. Hanya backend anda memegang kunci peribadi.",
                  ["Alamat HTTPS awam pada backend anda yang menyiarkan kunci awam sebagai dokumen JWKS, dan ", c("IM_PLATFORM_JWKS_URL"), " ditetapkan kepadanya pada setiap replika IM. Itu sahaja tetapan di sisi IM."],
                  "ID organisasi anda: ID snowflake sebagai teks boleh digunakan terus. Kedai, ejensi dan giliran tidak perlu didaftarkan.",
                ] },
                { type: "code", sample: s.platformEnv, caption: "IM" },
              ],
            },
            {
              id: "integration-calls",
              title: "Panggilan yang dibuat oleh backend anda",
              blocks: [
                { type: "table", head: ["Bila", "Panggilan", "Hasil"], rows: [
                  ["Pelanggan atau peniaga membuka sokongan", [c("POST /v1/platform/sessions"), " dengan penegasan ", c("requester")], "Sesi satu jam dan kod sekali guna"],
                  ["Staf membuka meja kerja", [c("POST /v1/platform/sessions"), " dengan penegasan ", c("staff")], "Sesi lapan jam dan kod sekali guna"],
                  ["Seseorang log keluar atau kehilangan akses", [c("POST /v1/platform/revocations"), " dengan penegasan ", c("revoke")], "Sesi dan sambungan mereka tamat"],
                  ["Organisasi ditutup atau dibuka semula", [c("POST /v1/platform/tenant-states"), " dengan penegasan ", c("tenant")], "Segala-galanya di bawahnya berhenti atau bersambung semula; data disimpan"],
                  ["Berlaku sesuatu yang perlu diketahui seseorang", [c("POST /v1/platform/notifications"), " dengan penegasan ", c("notify")], "Pemberitahuan tolak pada setiap perantinya, item peti masuk dalam aplikasi, SMS, e-mel atau WhatsApp, dengan sandaran"],
                ] },
              ],
            },
            {
              id: "operator",
              title: "Organisasi pengendali",
              blocks: [
                { type: "p", text: ["Organisasi peringkat teratas pertama yang diisytiharkan oleh penegasan dengan ", c("type"), " ", c("platform"), " menjadi organisasi pengendali; pentadbirnya melihat setiap organisasi dalam konsol. Hanya satu organisasi memegang peranan ini. Untuk menamakannya secara jelas, tetapkan ", c("IM_OPERATOR_TENANT"), " kepada ID organisasi tersebut."] },
              ],
            },
          ],
        },
        {
          id: "spring-boot",
          title: "Contoh Spring Boot",
          intro: [
            { type: "p", text: ["Integrasi Spring Boot 3 (Java 17+) yang lengkap. Kontrak API penuh ada dalam ", a("rujukan API", "/docs"), "."] },
          ],
          sections: [
            {
              id: "spring-config",
              title: "Konfigurasi dan kunci",
              blocks: [
                { type: "p", text: ["Kebergantungan ini membawa Nimbus JOSE + JWT, pustaka yang sudah digunakan Spring Security untuk OAuth2. ", c("SupportKeys"), " memuatkan kunci peribadi dan menyiarkan separuh awamnya."] },
                { type: "code", sample: s.pomDependency, caption: "pom.xml" },
                { type: "code", sample: s.applicationYml, caption: "application.yml" },
                { type: "code", sample: s.supportProperties },
                { type: "code", sample: s.supportKeys },
              ],
            },
            {
              id: "spring-client",
              title: "Klien penegasan",
              blocks: [
                { type: "code", sample: s.supportModels },
                { type: "code", sample: s.supportClient },
              ],
            },
            {
              id: "spring-endpoint",
              title: "Titik akhir sesi",
              blocks: [
                { type: "steps", items: [
                  "Sahkan pengguna semasa dengan Spring Security.",
                  "Tentukan organisasi: kedai, atau platform itu sendiri. Bina bersama rantaian induknya.",
                  ["Bagi ahli peniaga yang bertanya kepada platform, semak hak mewakili kedai, kemudian hantarnya sebagai ", c("org"), "."],
                  ["Bagi staf kedai, hantar penegasan staf dengan nama, ", c("role"), ", ", c("position"), " dan ", c("queues"), "."],
                  "Kembalikan kod sekali guna dan alamat sokongan kepada pelayar; simpan token sesi pada pelayan atau berikannya kepada SDK.",
                ] },
                { type: "code", sample: s.supportController },
              ],
            },
            {
              id: "spring-logout",
              title: "Batalkan semasa log keluar",
              blocks: [
                { type: "code", sample: s.logoutHandler },
              ],
            },
            {
              id: "spring-curl",
              title: "Setara curl",
              blocks: [
                { type: "code", sample: s.curlOpen },
                { type: "code", sample: s.sessionResponse, caption: "Respons" },
              ],
            },
          ],
        },
        {
          id: "open-support",
          title: "Buka sokongan dan log keluar",
          sections: [
            {
              id: "spring-client-side",
              title: "Buka halaman sokongan",
              blocks: [
                { type: "p", text: ["Respons sesi membawa ", c("handoff.code"), ". Buka halaman sokongan dengan ", c("#handoff=<code>"), ": kod berfungsi sekali sahaja, dalam masa satu minit, dan halaman menukarnya dengan sesinya sendiri. Staf membuka meja kerja dengan cara yang sama, dan pentadbir membuka ", c("/console#handoff=<code>"), "."] },
                { type: "code", sample: s.frontendOpen },
                { type: "note", tone: "warning", text: "Jangan letakkan token sesi dalam pautan. Token dalam pautan boleh digunakan semula daripada sejarah pelayar, atau dihantar kepada orang lain untuk meletakkan mereka dalam perbualan yang salah." },
              ],
            },
            {
              id: "open-sdk",
              title: "Atau gunakan SDK",
              blocks: [
                { type: "p", text: ["Aplikasi dan antara muka Web anda sendiri sebaliknya menghantar token sesi kepada SDK; lihat ", a("Web SDK", "#web-sdk"), ", ", a("Android", "#android"), " dan ", a("iOS", "#ios"), ". Sebelum jam tamat, klien meminta sesi baharu daripada backend anda."] },
              ],
            },
            {
              id: "revoke",
              title: "Log keluar dan pembatalan",
              blocks: [
                { type: "p", text: "Apabila pengguna log keluar, digantung, atau ahli kehilangan akses kepada kedai, hantar penegasan revoke dengan subjek dan kedai yang sama. Ia menamatkan setiap sesi identiti tersebut dan memutuskan sambungannya pada semua replika. Panggilan ini idempoten." },
              ],
            },
          ],
        },
        {
          id: "orgs-queues-context",
          title: "Organisasi, giliran dan konteks",
          sections: [
            {
              id: "who-talks",
              title: "Siapa bercakap dengan siapa",
              blocks: [
                { type: "table", head: ["Peminta", "Organisasi dalam penegasan", "Tuntutan"], rows: [
                  ["Pelanggan yang bertanya kepada kedai", "Kedai", [c("kind"), " customer, ", c("sub"), " = ID akaun pelanggan"]],
                  ["Pelanggan yang bertanya kepada platform", "Platform", [c("kind"), " customer, secara pilihan ", c("queue")]],
                  ["Ahli peniaga yang bertanya kepada platform", "Platform", [c("sub"), " = ID ahli, ", c("org"), " = kedai, selepas menyemak bahawa ahli itu boleh mewakilinya"]],
                  ["Ejen peniaga yang bertanya kepada platform", "—", "\"Hubungi sokongan platform\" dalam meja kerja; tiada panggilan backend"],
                ] },
                { type: "p", text: "Identiti, dan oleh itu sejarah perbualan, kekal sama untuk organisasi, subjek dan kedai yang sama." },
              ],
            },
            {
              id: "queue-routing",
              title: "Giliran",
              blocks: [
                { type: "list", items: [
                  [c("queue"), " menamakan giliran seperti Selepas jualan; ia dicipta pada penggunaan pertama, dan sesi menggunakannya untuk perbualan baharu."],
                  [c("queues"), " dalam penegasan staf menetapkan keahlian orang tersebut; giliran bernama mengehadkan pengambilan dan serahan kepada ahli."],
                  "Berikan giliran yang berasingan untuk pertanyaan pelanggan dan peniaga apabila staf yang berbeza mengendalikannya.",
                ] },
              ],
            },
            {
              id: "item-context",
              title: "Atribut yang disahkan dan konteks item",
              blocks: [
                { type: "list", items: [
                  [c("name"), " memberitahu ejen siapa peminta; ", c("attributes"), " membawa sehingga 12 fakta yang disahkan seperti tahap keahlian (label sehingga 32, nilai sehingga 200 aksara). Ejen melihatnya sebagai butiran yang disahkan."],
                  ["Item yang dibincangkan datang daripada pautan sokongan: ", c("?item_type=&item_id=&item_title=&item_url=&item_price="), ". Ia dilaporkan oleh klien, jadi ejen melihatnya sebagai tidak disahkan."],
                  ["Varian produk (SKU) ialah ", c("item.variant_id"), " (sehingga 128 aksara) dengan ", c("item.variant"), " yang menerangkannya, seperti \"Warna: Merah / Saiz: L\" (sehingga 120), dalam konteks perbualan atau ", c("pageContext({ item })"), " SDK. Ejen juga melihatnya sebagai tidak disahkan."],
                ] },
                { type: "code", sample: s.itemLink },
              ],
            },
            {
              id: "product-cards",
              title: "Kad produk",
              blocks: [
                { type: "p", text: "Apabila pelanggan membuka sokongan dari halaman produk, mereka meneruskan perbualan terbuka mereka, atau memulakan perbualan yang dinamakan sempena produk itu, dan bar \"Anda sedang bertanya tentang\" di atas kotak mesej memaparkan produk serta varian yang dipilih. Tiada apa-apa dihantar sehingga mereka memilih Hantar produk. Bar itu dipaparkan semula pada setiap lawatan sehingga kad terakhir dalam perbualan ialah produk dan varian itu, atau sehingga mereka memilih Bukan sekarang untuknya. Kad itu kemudian dipaparkan kepada kedua-dua pihak dengan imej, tajuk, harga, butiran dan pautan ke item." },
                { type: "list", items: [
                  ["Tambah ", c("item_image"), " (https) dan sehingga empat ", c("item_field=Label:Nilai"), " pada pautan sokongan. Kad memerlukan ", c("item_title"), "; hanya ", c("item_type=product"), " (atau tanpa jenis) ditawarkan sebagai kad."],
                  "Tajuk sehingga 120 aksara, harga sehingga 32, label butiran sehingga 32 dan nilai sehingga 120. Imej dan pautan mesti https.",
                  "Pelayar pelanggan yang membekalkan kad, jadi ejen melihat \"Diberikan oleh pelanggan, belum disahkan\". Semak harga dan stok dalam sistem anda sendiri.",
                  "Pelayan tidak pernah memuat turun imej atau halaman: pelayar memuatkan imej dari CDN anda tanpa perujuk. Gerbang membenarkan imej https untuk tujuan ini.",
                ] },
                { type: "code", sample: s.cardLink },
                { type: "p", text: ["Dalam antara muka atau aplikasi anda sendiri, panggil ", c("sendCard"), " (Web SDK), ", c("sendCard"), " (Android) atau ", c("sendCard(conversationId:card:requestKey:)"), " (iOS)."] },
                { type: "code", sample: s.sendCard },
              ],
            },
            {
              id: "quick-replies-sync",
              title: "Balasan pantas daripada katalog anda",
              blocks: [
                { type: "p", text: "Ejen memasukkan balasan pantas ke dalam mesej mereka. Pentadbir organisasi menyelenggara balasan kongsi dan setiap ejen boleh menyimpan balasan peribadi. Backend anda juga boleh menyelaraskan balasan kongsi dengan katalog produk atau Soalan Lazim anda, menggunakan kunci anda sendiri." },
                { type: "list", items: [
                  ["Buka sesi kakitangan pentadbir (", c("act"), " staff, ", c("role"), " admin) dan panggil ", c("PUT /v1/quick-replies/external"), " dengan tokennya. Sehingga 100 item setiap panggilan, semua atau tiada, 60 panggilan seminit bagi setiap organisasi."],
                  ["Setiap item mempunyai ", c("external_key"), ", ", c("title"), " (sehingga 80), ", c("texts"), " dalam zh-CN, en-US dan ms-MY (sehingga 2,000 setiap satu, sekurang-kurangnya satu) dan ", c("shortcut"), " pilihan."],
                  ["Skop: ", c("item_id"), " (dengan ", c("variant_id"), " pilihan), ", c("queue"), " (nama, dicipta jika tiada) atau ", c("queue_id"), ", atau tiada untuk seluruh organisasi. Berikan paling banyak satu."],
                  ["Kunci yang sama mengemas kini balasan di tempatnya dan mengekalkan kiraan penggunaannya; item yang sama dihantar semula melaporkan ", c("unchanged"), ". Pintasan yang sudah digunakan oleh balasan kongsi lain menjawab 409."],
                  ["Padam dengan ", c("POST /v1/quick-replies/external/deletions"), " dan sehingga 100 ", c("external_keys"), "; kunci yang tidak dikenali diabaikan, jadi cubaan semula adalah selamat."],
                  ["Teks boleh mengandungi ", c("{customer_name}"), ", ", c("{agent_name}"), ", ", c("{product_title}"), " dan ", c("{organization_name}"), ". Klien ejen mengisinya apabila balasan dimasukkan; kurungan kerinting lain ditolak."],
                ] },
                { type: "p", text: "Apabila ejen membuka perbualan, balasan untuk varian pelanggan disenaraikan dahulu, kemudian produk, kemudian baris gilir, kemudian seluruh organisasi. Dalam setiap tahap, balasan peribadi didahulukan sebelum balasan kongsi, kemudian yang paling kerap digunakan, kemudian mengikut tajuk. Balasan varian tidak pernah dipaparkan untuk varian lain produk yang sama." },
                { type: "code", sample: s.quickReplySync },
              ],
            },
          ],
        },
        {
          id: "product-catalog",
          title: "Katalog produk",
          intro: [
            { type: "p", text: "Ejen mencari produk anda secara langsung dan menghantar kad produk yang dibina oleh IM daripada data anda, termasuk varian yang ditanya oleh pelanggan. IM tidak menyimpan salinan katalog anda: ia memanggil dua titik akhir baca sahaja pada backend anda, ditandatangani dengan kuncinya sendiri." },
          ],
          sections: [
            {
              id: "catalog-setup",
              title: "Hidupkan",
              blocks: [
                { type: "steps", items: [
                  ["Sediakan dua titik akhir di bawah pada backend anda, dan terima hanya permintaan yang ditandatangani oleh IM."],
                  ["Tetapkan ", c("IM_PLATFORM_CATALOG_URL"), " kepada URL asasnya dan ", c("IM_SETTINGS_KEY"), " pada setiap replika IM, kemudian mulakan semula."],
                  ["Klien melihat ", c("catalog"), " true dalam ", c("GET /v1/capabilities"), ". Tanpa URL, ciri ini dimatikan dan titik akhir katalog menjawab 404."],
                ] },
                { type: "code", sample: s.catalogEnv, caption: "IM" },
              ],
            },
            {
              id: "catalog-auth",
              title: "Sahkan panggilan IM",
              blocks: [
                { type: "p", text: ["Setiap panggilan membawa ", c("Authorization: Bearer <JWT>"), " yang ditandatangani dengan kunci Ed25519 IM (", c("alg"), " EdDSA). IM mencipta kunci itu apabila mula-mula diperlukan dan menyiarkan bahagian awamnya di ", c("GET /v1/platform/jwks.json"), " (awam, simpan dalam cache selama 5 minit). ", c("Accept-Language"), " membawa bahasa perbualan atau pengguna."] },
                { type: "table", head: ["Tuntutan", "Nilai"], rows: [
                  [[c("iss")], [c("7link-im")]],
                  [[c("aud")], ["Asal (origin) ", c("IM_PLATFORM_CATALOG_URL"), ", contohnya ", c("https://platform.example.com")]],
                  [[c("iat"), ", ", c("exp")], "Masa dikeluarkan dan tamat tempoh, berselang 60 saat"],
                  [[c("jti")], "Unik bagi setiap panggilan"],
                  [[c("tenant")], "ID organisasi yang digunakan oleh penegasan anda; pulangkan produk organisasi itu sahaja"],
                  [[c("sub")], "ID aktor IM bagi ejen atau peminta"],
                  [[c("role")], [c("agent"), " atau ", c("requester")]],
                ] },
                { type: "code", sample: s.catalogToken },
              ],
            },
            {
              id: "catalog-contract",
              title: "Titik akhir yang dipanggil oleh IM",
              blocks: [
                { type: "table", head: ["Panggilan", "Jawapan"], rows: [
                  [[c("GET {base}/products?q=&cursor=&limit=")], [c("{items: [product], next_cursor}"), "; ", c("limit"), " ialah 1 hingga 50, ", c("next_cursor"), " sehingga 512 aksara boleh cetak, tiada pada halaman terakhir. Ejen sahaja."]],
                  [[c("GET {base}/products/{id}")], ["Satu produk, atau 404 jika ia tidak wujud. Ejen, dan peminta untuk produk perbualan mereka sendiri."]],
                ] },
                { type: "table", head: ["Medan", "Peraturan"], rows: [
                  [[c("id")], "Wajib, sehingga 128 aksara"],
                  [[c("title")], "Wajib, sehingga 120 aksara"],
                  [[c("price")], "Teks paparan pilihan sehingga 32 aksara, contohnya RM 59.00"],
                  [[c("image"), ", ", c("url")], "Pilihan, https sahaja, tanpa nama pengguna atau kata laluan"],
                  [[c("options")], ["Sehingga 3 ", c("{name, values}"), ": nama sehingga 32 aksara, 1 hingga 100 nilai berbeza, setiap satu sehingga 120"]],
                  [[c("variants")], ["Sehingga 100 ", c("{id, title?, options, price?, image?, url?, available}"), ": ", c("options"), " menamakan satu nilai tersenarai bagi setiap pilihan; ", c("available"), " false bermaksud kehabisan stok"]],
                ] },
                { type: "list", items: [
                  "Teks tidak boleh mengandungi aksara kawalan atau aksara arah teks. IM mengetepikan varian atau hasil carian yang melanggar peraturan ini; produk yang semua variannya tidak sah, atau carian satu produk yang melanggarnya, dianggap gagal.",
                  ["IM menunggu paling lama 3 saat, membaca paling banyak 1 MiB, dan mengikut ubah hala pada asal yang sama sahaja. Kegagalan menjawab 503 dengan ", c("catalog_unavailable"), " kepada klien dan direkodkan dalam log; 404 anda menjawab 404."],
                  "IM menyimpan satu produk dalam cache sehingga 30 saat bagi setiap organisasi dan bahasa, jadi jangan ubah produk mengikut pengguna.",
                ] },
                { type: "code", sample: s.catalogProduct },
              ],
            },
            {
              id: "catalog-cards",
              title: "Kad dengan varian",
              blocks: [
                { type: "list", items: [
                  ["Ejen yang ditugaskan menghantar ", c("POST /v1/conversations/{id}/catalog-cards"), " dengan ", c("product_id"), " dan ", c("variant_id"), ". IM mengambil produk itu dan membina kad: tajuk, nilai pilihan varian sebagai medan, serta harga, imej dan pautan varian menggantikan milik produk. Kad itu membawa ", c("source"), " catalog dan klien memaparkannya sebagai disahkan."],
                  ["Produk yang mempunyai varian memerlukan satu varian: tanpanya jawapan ialah 400 ", c("variant_required"), "; varian yang tiada dalam produk menjawab 400 ", c("unknown_variant"), ". Varian yang tidak tersedia masih boleh dihantar; kad memaparkannya sebagai kehabisan stok."],
                  ["Kad pelanggan masih datang daripada klien dan kekal tidak disahkan. Apabila halaman produk memberikan varian yang lengkap, klien menghantarnya dengan ", c("variant_id"), "; jika tidak, ia mengambil ", c("GET /v1/catalog/products/{id}?conversation_id="), " dan meminta pelanggan memilih. Dengan katalog dikonfigurasikan, IM menyemak bahawa varian itu wujud."],
                ] },
                { type: "code", sample: s.catalogSdk },
              ],
            },
            {
              id: "catalog-spring",
              title: "Contoh Spring Boot",
              blocks: [
                { type: "p", text: ["Pelayan sumber mengesahkan token IM; pengawal menjawab daripada perkhidmatan produk anda sendiri dalam bahasa pemanggil. ", c("SupportProperties"), " ialah konfigurasi daripada contoh sesi."] },
                { type: "code", sample: s.catalogDependency, caption: "pom.xml" },
                { type: "code", sample: s.catalogSecurity },
                { type: "code", sample: s.catalogController },
              ],
            },
          ],
        },
        {
          id: "channels",
          title: "E-mel, pemberitahuan tolak dan panggilan",
          sections: [
            {
              id: "channels-email",
              title: "E-mel",
              blocks: [
                { type: "p", text: ["Tetapkan ", c("IM_MAIL_CONFIG"), " kepada laluan tatasusunan peti mel JSON. Setiap peti mel mempunyai ", c("id"), ", ", c("tenant"), ", ", c("queue_id"), " pilihan dan ", c("token"), " sekurang-kurangnya 32 bait."] },
                { type: "list", items: [
                  ["Masuk: gerbang mel yang dipercayai menghantar mesej ke ", c("/v1/mail/inbound/{mailbox}"), " dengan pengepala ", c("X-IM-Mail-Token"), "."],
                  ["Keluar: objek ", c("outbound"), " peti mel (", c("url"), ", ", c("token"), ", ", c("message_id_domain"), ") menghantar balasan ejen ke gerbang."],
                ] },
                { type: "code", sample: s.mailConfig },
              ],
            },
            {
              id: "channels-push",
              title: "Pemberitahuan mudah alih",
              blocks: [
                { type: "p", text: [c("IM_PUSH_CONFIG"), " ialah laluan fail JSON yang memegang kelayakan pemberitahuan tolak bagi setiap aplikasi: ", c("apps"), " memetakan ID aplikasi (huruf kecil, digit, ", c("_"), " dan ", c("-"), ") kepada tetapan ", c("apns"), " dan ", c("fcm"), " aplikasi itu, untuk 1 hingga 32 aplikasi. APNs menggunakan ", c("key_file"), ", ", c("key_id"), ", ", c("team_id"), ", ", c("topic"), " dan ", c("sandbox"), "; dayakan ", c("pushkit"), " untuk panggilan latar belakang. FCM menggunakan ", c("credentials_file"), " dan ", c("project_id"), "."] },
                { type: "code", sample: s.pushConfig },
                { type: "note", tone: "note", text: ["Fail satu aplikasi yang lama, dengan ", c("apns"), " dan ", c("fcm"), " di peringkat atas, masih berfungsi dan menjadi aplikasi ", c("default"), ". Satu fail tidak boleh mencampurkan kedua-dua bentuk. Fail yang sama juga mengkonfigurasikan SMS, e-mel dan WhatsApp: lihat ", a("SMS, e-mel dan WhatsApp", "#channels-messaging"), ". Pengendali juga boleh menyediakan aplikasi tolak dalam konsol, dengan fail kunci dimuat naik: lihat ", a("Integrasi", "#console-integrations"), "."] },
                { type: "p", text: ["Peranti dimiliki oleh orang yang log masuk, sekali bagi setiap organisasi, bukan oleh sesi yang mendaftarkannya. Daftarkannya dengan ", c("PUT /v1/devices/{installation_id}/{platform}"), " (", c("apns"), ", ", c("pushkit"), " atau ", c("fcm"), "). Selain ", c("token"), ", badan permintaan menerima ", c("app_id"), " pilihan (lalai ", c("default"), "; aplikasi lain mesti ada dalam konfigurasi), ", c("locale"), " (BCP 47; memilih bahasa pemberitahuan) dan ", c("time_zone"), " (IANA). ", c("registerDevice"), " dalam SDK hanya menghantar token, jadi peranti tersebut menggunakan aplikasi ", c("default"), "."] },
                { type: "code", sample: s.deviceRegistration },
                { type: "list", items: [
                  "Pendaftaran bertahan 90 hari dan dibaharui dengan mendaftar semula; orang itu terus menerima makluman selepas sesinya tamat.",
                  "Log keluar membuang peranti yang didaftarkan oleh sesi itu. Pembatalan atau staf yang dinyahdayakan membuang semua peranti orang itu, begitu juga token yang dilaporkan tidak sah oleh APNs atau FCM.",
                  "Token yang telah didaftarkan oleh orang lain dalam organisasi dan aplikasi yang sama berpindah kepada pemilik baharu.",
                ] },
                { type: "p", text: ["Makluman sokongan menggunakan dua kategori yang disediakan IM bagi setiap organisasi dan aplikasi: ", c("im.message"), " untuk mesej baharu, yang boleh dimatikan, dan ", c("im.call"), " untuk panggilan masuk, yang dikunci. Makluman dihantar hanya selagi mesej belum dibaca atau panggilan masih berdering. Untuk menghantar pemberitahuan anda sendiri, lihat ", a("Pemberitahuan dari backend anda", "#notifications"), "."] },
              ],
            },
            {
              id: "channels-messaging",
              title: "SMS, e-mel dan WhatsApp",
              blocks: [
                { type: "p", text: ["Pemberitahuan dari backend anda juga boleh dihantar sebagai SMS, e-mel dan mesej templat WhatsApp. Pengendali mengkonfigurasikan pembekal dalam konsol operasi di bawah ", a("Integrasi", "#console-integrations"), ", diuji dan digunakan pada setiap replika tanpa mula semula. Kelayakannya juga boleh, atau sebaliknya, terletak dalam fail ", c("IM_PUSH_CONFIG"), " yang sama, di sebelah ", c("apps"), ", dalam bahagian pilihan ", c("sms"), ", ", c("email"), " dan ", c("whatsapp"), ", diterangkan di bawah dengan medan yang sama; fail memberi nilai permulaan, nilai konsol mengatasi item, dan Set semula kembali kepada fail. Pemberitahuan yang meminta saluran tanpa pembekal menerima 503; bahagian yang tidak sah menghentikan pelayan semasa dimulakan."] },
                { type: "code", sample: s.messagingConfig },
                { type: "table", head: ["Bahagian", "Medan"], rows: [
                  [[c("sms.providers")], ["1–16 pembekal bernama. ", c("type"), " ", c("aliyun"), " memerlukan ", c("access_key_id"), ", ", c("access_key_secret"), " dan ", c("sign_name"), " (tandatangan yang diluluskan); nombor +86 dihantar tanpa kod negara. ", c("type"), " ", c("onewaysms"), " memerlukan ", c("username"), ", ", c("password"), " dan ", c("sender_id"), ", dengan ", c("prefix"), " pilihan yang diletakkan sebelum setiap mesej, seperti ", c("RM0.00 "), " di Malaysia. Kedua-duanya menerima ", c("endpoint"), " pilihan dan ", c("callback_key"), " 32–256 aksara boleh cetak, sebahagian daripada URL laporan pembekal itu sendiri di bawah."]],
                  [[c("sms.routes")], ["1–256 laluan daripada awalan kod dail (1–8 digit) kepada pembekal. Awalan padanan terpanjang diutamakan dan ", c("*"), " mengambil semua nombor lain; nombor yang tiada laluan padan dilangkau dengan ", c("no_route"), ". Negara atau pembekal baharu hanya memerlukan perubahan konfigurasi."]],
                  [[c("sms.callback_key")], ["Pilihan dan lapuk: kunci yang dikongsi semua pembekal dalam URL laporan v2.1.0. Pembekal tanpa ", c("callback_key"), " sendiri memerlukannya."]],
                  [[c("email")], [c("url"), " dan ", c("token"), " (32+ aksara) bagi get laluan mel HTTP yang menggunakan protokol keluar ", c("IM_MAIL_CONFIG"), ", alamat ", c("from"), ", ", c("message_id_domain"), ", ", c("public_url"), " (alamat https awam pelayan ini, digunakan dalam pautan berhenti langgan) dan ", c("callback_key"), " (32+ aksara). Ia berasingan daripada peti mel sokongan."]],
                  [[c("whatsapp")], [c("phone_number_id"), " dan ", c("access_token"), " bagi WhatsApp Cloud API, ", c("app_secret"), " Meta (32+ aksara; menyemak tandatangan laporan) dan ", c("verify_token"), " sekurang-kurangnya 16 aksara; ", c("api_version"), " pilihan (lalai ", c("v21.0"), ")."]],
                ] },
                { type: "p", text: ["Laporan pembekal mengubah mesej daripada accepted kepada delivered atau rejected, dan kegagalan memulakan langkah sandaran seterusnya. Masukkan alamat ini di setiap pembekal, dengan hos https awam pelayan ini. Bagi pembekal SMS dan get laluan mel yang disimpan dalam konsol, kuncinya dijana pada simpanan pertama: salin URL penuh daripada ", a("Integrasi", "#console-integrations"), " dan tampalkannya di pembekal; Putar kunci menggantikannya, dan URL lama berhenti berfungsi serta-merta."] },
                { type: "table", head: ["Pembekal", "Di mana", "URL laporan"], rows: [
                  ["Aliyun SMS", "Konsol SMS, 通用设置 → 回执消息: SmsReport melalui tolakan kelompok HTTP", [c("POST /v1/notification-callbacks/sms/{provider}/{callback_key}")]],
                  ["OneWaySMS", ["URL laporan penghantaran akaun; OneWaySMS menambah ", c("mtid"), " dan ", c("status")], [c("GET /v1/notification-callbacks/sms/{provider}/{callback_key}")]],
                  ["Meta (WhatsApp)", ["Papan pemuka aplikasi, konfigurasi WhatsApp: URL panggil balik dan ", c("verify_token"), "; langgan medan messages"], [c("GET"), " dan ", c("POST /v1/notification-callbacks/whatsapp")]],
                  ["Get laluan mel", ["Menghantar ", c("{events: [{message_id, event}]}"), ", event ", c("delivered"), ", ", c("bounced"), ", ", c("complained"), " atau ", c("failed"), ", sehingga 500 setiap panggilan"], [c("POST /v1/notification-callbacks/email/{email.callback_key}")]],
                ] },
                { type: "note", tone: "note", text: [c("{provider}"), " ialah nama pembekal dalam ", c("sms.providers"), ". Laporan hanya mengubah mesej pembekal itu, jadi dua akaun pembekal yang sama boleh berkongsi ID mesej. Setiap jenis hanya menjawab pada kaedahnya sendiri; selainnya 404. URL v2.1.0 ", c("POST /v1/notification-callbacks/aliyun/{sms.callback_key}"), " dan ", c("GET /v1/notification-callbacks/onewaysms/{sms.callback_key}"), " masih berfungsi tetapi lapuk: ia memadankan laporan antara mesej semua pembekal."] },
                { type: "note", tone: "note", text: ["Status OneWaySMS 0 dan 1 dikira sebagai dihantar, 100 ialah sementara dan diabaikan, selainnya gagal; sahkan perkara ini dengan OneWaySMS pada akaun langsung anda. E-mel yang melantun atau diadukan turut menyekat alamat itu: lihat ", a("Sekatan dan berhenti langgan", "#notify-suppressions"), "."] },
              ],
            },
            {
              id: "channels-calls",
              title: "Panggilan suara",
              blocks: [
                { type: "p", text: ["Tetapkan ", c("IM_AGORA_APP_ID"), " dan ", c("IM_AGORA_APP_CERTIFICATE"), " untuk mendayakan suara bagi setiap organisasi. Untuk beberapa pembekal atau versi, tetapkan ", c("IM_RTC_CONFIG"), " sebaliknya, dengan fail yang sama pada setiap replika."] },
                { type: "code", sample: s.rtcConfig },
                { type: "p", text: "Panggilan berdering sehingga 45 saat dan boleh berlangsung sehingga dua jam; kelayakan sertai bertahan paling lama dua minit." },
              ],
            },
          ],
        },
        {
          id: "notifications",
          title: "Pemberitahuan dari backend anda",
          intro: [
            { type: "p", text: ["Modul yang memaklumkan orang tentang mesej dan panggilan sokongan juga menghantar pemberitahuan anda sendiri, seperti pesanan yang telah dihantar: sebagai pemberitahuan tolak ke telefon mereka melalui APNs dan FCM, ke peti masuk dalam aplikasi, dan sebagai mesej SMS, e-mel atau WhatsApp, dengan sandaran daripada satu saluran ke saluran seterusnya. Backend anda menentukan kandungan dan penerima serta menandatangani setiap panggilan dengan penegasan, sama seperti sesi; IM merekod setiap penghantaran. Konfigurasikan saluran dahulu: lihat ", a("E-mel, pemberitahuan tolak dan panggilan", "#channels"), "."] },
          ],
          sections: [
            {
              id: "notify-categories",
              title: "Daftar kategori",
              blocks: [
                { type: "p", text: ["Setiap pemberitahuan menamakan satu kategori, dan orang menghidupkan atau mematikan kategori dalam tetapan pemberitahuan mereka. Daftarkan setiap kategori sekali dengan ", c("act"), " ", c("notify.category"), " di ", c("POST /v1/platform/notification-categories"), "; menghantar kunci yang sama sekali lagi akan mengubahnya."] },
                { type: "table", head: ["Medan", "Peraturan"], rows: [
                  [[c("key")], ["Huruf kecil, digit, ", c("."), ", ", c("_"), " dan ", c("-"), ", bermula dengan huruf, sehingga 64 aksara. Kunci yang bermula dengan ", c("im."), " milik IM"]],
                  [[c("kind")], [c("transactional"), " atau ", c("marketing"), ". Seseorang boleh mematikan semua kategori pemasaran dengan satu suis"]],
                  [[c("names"), ", ", c("descriptions")], "Teks bagi setiap bahasa, sehingga 60 dan 200 aksara, dipaparkan dalam senarai tetapan"],
                  [[c("default_enabled")], "Terpakai sehingga orang itu membuat pilihan; true jika ditinggalkan"],
                  [[c("locked")], ["Tidak boleh dimatikan; memerlukan ", c("default_enabled"), " true"]],
                  [[c("app"), ", ", c("position"), ", ", c("disabled")], ["Satu aplikasi sahaja (lalai semua aplikasi), susunan dalam senarai (−1000 hingga 1000), dan ", c("true"), " untuk berhenti menggunakan kategori itu"]],
                  [[c("shared")], ["Menjadikan kategori tersedia kepada setiap organisasi. Diterima hanya daripada ", a("organisasi pengendali", "#operator"), "; organisasi lain menerima 403"]],
                ] },
                { type: "p", text: "Seseorang melihat versi kunci yang paling khusus: milik organisasinya sendiri sebelum yang dikongsi, dan yang khusus untuk aplikasinya sebelum yang untuk semua aplikasi." },
              ],
            },
            {
              id: "notify-send",
              title: "Hantar pemberitahuan",
              blocks: [
                { type: "p", text: [c("act"), " ", c("notify"), " di ", c("POST /v1/platform/notifications"), " menghantar kepada 1–100 orang. Tuntutan ", c("notification"), " mengandungi:"] },
                { type: "list", items: [
                  [c("client_ref"), ": rujukan anda sendiri, 1–64 aksara ASCII boleh cetak. Ia menjadikan panggilan idempoten: menghantarnya semula memulangkan pemberitahuan pertama dengan ", c("duplicate"), " true tanpa menghantar apa-apa, jadi cubaan semula selepas tamat masa adalah selamat."],
                  [c("category"), " (didaftarkan dan didayakan) dan ", c("app"), " (aplikasi dalam konfigurasi pemberitahuan tolak, lalai ", c("default"), ")."],
                  [c("targets"), ": ", c("{sub}"), " untuk pelanggan, ", c("{sub, org}"), " untuk orang yang mewakili kedai, atau ", c("{sub, staff: true}"), " untuk staf, dengan ID yang sama seperti dalam penegasan sesi. Kategori transaksi juga menerima ", c("{phone}"), " atau ", c("{email}"), " sahaja: lihat ", a("Kenalan dan alamat langsung", "#notify-contacts"), "."],
                  [c("content"), ": ", c("title"), " dan ", c("body"), " bagi setiap bahasa (sehingga 100 dan 1000 aksara), atau ", c("loc_key"), " dengan ", c("loc_args"), " untuk teks yang diterjemahkan oleh aplikasi; pilihan ", c("link"), ", ", c("data"), " (sehingga 20 rentetan), ", c("badge"), ", ", c("sound"), " dan ", c("image"), " https. Setiap peranti menerima teks mengikut lokalnya, kemudian bahasanya, kemudian en-US."],
                  [c("ttl_seconds"), " 0–604800 (lalai 86400), ", c("priority"), " ", c("normal"), " atau ", c("high"), ", dan ", c("collapse_key"), " pilihan."],
                  [c("channels"), " (lalai ", c("push"), " sahaja) dan sehingga tiga saluran ", c("fallback"), ", daripada ", c("push"), ", ", c("inbox"), ", ", c("sms"), ", ", c("email"), " dan ", c("whatsapp"), ", setiap satu sekali sahaja: lihat ", a("Saluran dan sandaran", "#notify-channels"), "."],
                  [c("template"), " ", c("{key, vars}"), " sebagai ganti teks ", c("content"), "; SMS dan WhatsApp memerlukannya. ", c("link"), ", ", c("data"), " dan tambahan lain ", c("content"), " masih terpakai. ", c("locale"), " ialah bahasa bagi alamat langsung dan bagi orang yang kenalannya tiada bahasa: lihat ", a("Templat", "#notify-templates"), "."],
                  [c("topic"), " atau ", c("audience"), " sebagai ganti ", c("targets"), ", dan ", c("send_at"), " untuk menghantar kemudian: lihat ", a("Penghantaran topik dan siaran", "#notify-broadcast"), " serta ", a("Penghantaran berjadual dan pembatalan", "#notify-schedule"), "."],
                ] },
                { type: "code", sample: s.notifyClient },
                { type: "code", sample: s.notifyCurl },
                { type: "p", text: ["Respons terus memberitahu apa yang berlaku: bilangan penghantaran ", c("queued"), " (satu bagi setiap peranti atau alamat; item peti masuk dikira terus sebagai dihantar), bilangan penghantaran ", c("skipped"), " yang tidak dibuat (tiada peranti atau alamat, dimatikan, disekat atau melebihi had setiap alamat), sasaran ", c("unknown"), " yang tidak pernah dilihat IM (tiada apa-apa dihantar kepada mereka), ", c("duplicate"), ", dan ", c("scheduled"), ", true apabila penghantaran dibariskan kemudian dan kiraannya 0."] },
                { type: "code", sample: s.notifySent, caption: "Respons" },
              ],
            },
            {
              id: "notify-channels",
              title: "Saluran dan sandaran",
              blocks: [
                { type: "p", text: ["Setiap saluran dalam ", c("channels"), " dicuba untuk setiap sasaran serentak. Saluran ", c("fallback"), " dicuba satu demi satu, bagi setiap orang, selagi belum ada yang diterima: orang itu tiada peranti atau alamat, mematikan kategori itu untuk saluran tersebut, alamatnya disekat atau melebihi hadnya, pembekal menolak mesej, atau laporan penghantarannya menyatakan gagal. Peti masuk tidak pernah dikira sebagai sampai kepada seseorang."] },
                { type: "table", head: ["Saluran", "Dihantar ke", "Kandungan"], rows: [
                  [[c("push")], ["Setiap peranti berdaftar orang itu dalam ", c("app"), " pemberitahuan"], "Teks atau templat"],
                  [[c("inbox")], ["Peti masuk orang itu dalam aplikasi: lihat ", a("Peti masuk dalam aplikasi", "#notify-inbox")], "Teks atau templat; tanpa templat peti masuk, templat push digunakan"],
                  [[c("sms"), ", ", c("whatsapp")], "Telefon kenalan bagi orang yang dikenali, atau sasaran telefon langsung", "Templat sahaja"],
                  [[c("email")], "E-mel kenalan bagi orang yang dikenali, atau sasaran e-mel langsung", "Teks atau templat; nama kategori menjadi subjek jika tiada"],
                ] },
                { type: "code", sample: s.notifyChannels },
                { type: "p", text: ["Dalam contoh di atas, orang yang dikenali menerima pemberitahuan tolak dan item peti masuk, kemudian WhatsApp, SMS dan e-mel secara bergilir jika pemberitahuan tolak tidak sampai ke mana-mana peranti. Nombor telefon langsung melangkau push dan peti masuk lalu terus ke WhatsApp, kemudian SMS. Setiap mesej SMS, e-mel dan WhatsApp dijana sejurus sebelum dihantar, jadi templat yang dibetulkan pada masa itu terpakai; cubaan semula mengikut push."] },
              ],
            },
            {
              id: "notify-templates",
              title: "Templat",
              blocks: [
                { type: "p", text: ["Daftarkan teks sekali bagi setiap kunci, saluran dan bahasa dengan ", c("act"), " ", c("notify.template"), " di ", c("POST /v1/platform/notification-templates"), "; menghantar kunci, saluran dan bahasa yang sama sekali lagi akan menggantikannya. Penghantaran menamakan kunci dalam ", c("template"), " dan mengisi pembolehubahnya daripada ", c("vars"), " (sehingga 20, setiap satu sehingga 200 aksara)."] },
                { type: "table", head: ["Medan", "Peraturan"], rows: [
                  [[c("key"), ", ", c("channel")], ["Kunci seperti kunci kategori; ", c("push"), ", ", c("inbox"), ", ", c("sms"), ", ", c("email"), " atau ", c("whatsapp")]],
                  [[c("locale")], ["Tag BCP 47, atau ", c("*"), " (lalai) untuk sebarang bahasa"]],
                  [[c("body"), ", ", c("subject"), ", ", c("html")], ["Teks sehingga 10,000 aksara dengan pemegang tempat ", c("{{name}}"), ". ", c("subject"), " (sehingga 200) ialah tajuk push atau peti masuk dan wajib bagi e-mel; ", c("html"), " untuk e-mel sahaja. SMS dan WhatsApp hanya menerima ", c("body")]],
                  [[c("variables")], ["Sehingga 20 nama; setiap pemegang tempat mesti disenaraikan. Nilai dilepaskan HTML dalam ", c("html")]],
                  [[c("provider_refs")], ["Templat pembekal sendiri yang diluluskan, mengikut nama pembekal: pembekal Aliyun SMS dalam ", c("sms.providers"), " dipetakan kepada kod templatnya (", c("SMS_…"), "), ", c("whatsapp"), " kepada nama templat WhatsApp yang diluluskan. Pembolehubah dihantar mengikut susunan ", c("variables"), ". OneWaySMS tidak memerlukannya: ia menghantar ", c("body"), " yang telah dijana."]],
                  [[c("disabled"), ", ", c("shared")], [c("true"), " berhenti menggunakan templat; ", c("shared"), " menjadikannya tersedia kepada setiap organisasi dan diterima hanya daripada ", a("organisasi pengendali", "#operator")]],
                ] },
                { type: "code", sample: s.notifyTemplates },
                { type: "p", text: ["Penghantaran menggunakan templat kunci itu milik organisasi sendiri jika ada, jika tidak yang dikongsi; kemudian lokal tepat, bahasanya, ", c("*"), ", en-US dan akhirnya mana-mana. Mesej SMS atau WhatsApp yang templatnya tiada entri bagi pembekal yang dipilih ditolak dengan ", c("template_unmapped"), ", dan yang tiada templat langsung dengan ", c("template_missing"), "; kedua-duanya memulakan langkah sandaran seterusnya. Daftarkan templat WhatsApp bagi setiap bahasa, kerana Meta meluluskan setiap bahasa secara berasingan."] },
              ],
            },
            {
              id: "notify-contacts",
              title: "Kenalan dan alamat langsung",
              blocks: [
                { type: "p", text: ["IM mengetahui nombor telefon dan alamat e-mel orang hanya daripada backend anda. Tetapkannya dengan ", c("act"), " ", c("notify.contact"), " di ", c("POST /v1/platform/notification-contacts"), ": ", c("contacts"), " menyenaraikan sehingga 100 ", c("{target, phone, email, locale}"), ", dengan ", c("target"), " ditulis seperti sasaran penghantaran. Medan yang ditinggalkan kekal seperti sedia ada dan rentetan kosong membuangnya. Telefon dalam format E.164 (", c("+60123456789"), "; ruang, sengkang, titik dan kurungan dibuang). Respons menyenaraikan sasaran ", c("unknown"), " yang tidak pernah dilihat IM; kenalan mereka tidak disimpan."] },
                { type: "code", sample: s.notifyContacts },
                { type: "list", items: [
                  ["Orang yang dikenali menerima SMS dan WhatsApp di telefon kenalan dan e-mel di e-mel kenalan, dalam ", c("locale"), " kenalan, atau ", c("locale"), " penghantaran jika tiada."],
                  ["Sasaran juga boleh ditulis sebagai ", c("{phone}"), " atau ", c("{email}"), " sahaja, untuk orang yang belum mempunyai akaun, seperti kod pendaftaran. Hanya kategori transaksi menerimanya (jika tidak 400), ", c("locale"), " penghantaran memilih bahasa, dan tiada pilihan untuk disemak; sekatan dan had alamat masih terpakai."],
                  "Membatalkan seseorang membuang kenalan dan peti masuknya bersama perantinya. Perubahan kenalan diaudit dengan alamat bertopeng.",
                ] },
              ],
            },
            {
              id: "notify-inbox",
              title: "Peti masuk dalam aplikasi",
              blocks: [
                { type: "p", text: [c("inbox"), " dalam ", c("channels"), " menyimpan pemberitahuan dalam peti masuk setiap orang yang dikenali yang tidak mematikan kategori itu, supaya aplikasi boleh memaparkannya walaupun pemberitahuan tolak terlepas. Aplikasi membacanya dengan token sesi orang itu; teks dijana dalam ", c("locale"), " pembaca (lalai Accept-Language) semasa disenaraikan. Item disimpan selama ", c("notify.inbox_days"), " (90 hari secara lalai)."] },
                { type: "table", head: ["Titik akhir", "Kesan"], rows: [
                  [[c("GET /v1/notification-inbox")], ["Item bagi satu ", c("app"), " (lalai ", c("default"), "), terbaharu dahulu, dengan ", c("unread"), " (kiraan) dan kursor ", c("next"), "; ", c("unread=true"), " menyenaraikan item belum dibaca sahaja; ", c("limit"), " sehingga 100"]],
                  [[c("POST /v1/notification-inbox/read")], [c("ids"), " (sehingga 100) atau ", c("all"), " menandakan item sebagai dibaca; jawapan menyatakan berapa yang berubah"]],
                  [[c("DELETE /v1/notification-inbox/{id}")], "Membuang satu item"],
                ] },
                { type: "code", sample: s.notificationInbox },
              ],
            },
            {
              id: "notify-suppressions",
              title: "Sekatan dan berhenti langgan",
              blocks: [
                { type: "p", text: ["Alamat yang disekat tidak menerima apa-apa pada saluran itu daripada organisasi anda; penghantaran dilangkau dengan ", c("suppressed"), ". Sekat atau nyahsekat alamat dengan ", c("act"), " ", c("notify.suppression"), " di ", c("POST /v1/platform/notification-suppressions"), ": ", c("suppression"), " ialah ", c("{channel, address, reason, remove}"), ", dengan ", c("channel"), " ", c("sms"), ", ", c("email"), " atau ", c("whatsapp"), "."] },
                { type: "table", head: ["Sebab", "Ditetapkan oleh", "Menyekat"], rows: [
                  [[c("manual")], "Backend anda (lalai)", "Setiap kategori"],
                  [[c("bounced"), ", ", c("complained")], "Laporan get laluan mel, atau backend anda", "Setiap kategori"],
                  [[c("unsubscribed")], "Backend anda", ["Kategori pemasaran sahaja; ", c("bounced"), ", ", c("complained"), " atau ", c("manual"), " yang kemudian menggantikannya"]],
                ] },
                { type: "p", text: ["E-mel pemasaran kepada orang yang dikenali membawa pautan berhenti langgan satu klik yang ditandatangani (", c("List-Unsubscribe"), ", RFC 8058) ke ", c("/v1/notification-unsubscribe"), " pada ", c("public_url"), " konfigurasi e-mel. Membukanya memaparkan halaman pengesahan dalam bahasa pembaca; mengesahkannya mematikan kategori itu untuk e-mel sahaja, seolah-olah orang itu melakukannya dalam aplikasi. Pautan ditandatangani dengan kunci yang diterbitkan daripada token get laluan mel, jadi tiada apa-apa lagi untuk dikonfigurasikan."] },
              ],
            },
            {
              id: "notify-topics",
              title: "Topik",
              blocks: [
                { type: "p", text: ["Topik ialah kumpulan orang bernama dalam satu aplikasi, seperti mereka yang mahukan amaran harga. Topik tidak perlu didaftarkan; kuncinya mengikut peraturan kunci kategori. Tambah atau buang orang dengan ", c("act"), " ", c("notify.topic"), " di ", c("POST /v1/platform/notification-topics"), ": ", c("topic"), " ialah ", c("{app, topic, add, remove}"), ", dengan sehingga 100 orang dalam setiap ", c("add"), " dan ", c("remove"), ", ditulis ", c("{sub}"), ", ", c("{sub, org}"), " atau ", c("{sub, staff: true}"), ". Orang yang sudah berada di dalam atau di luar topik dibiarkan. Respons mengira ", c("added"), " dan ", c("removed"), " serta menyenaraikan orang ", c("unknown"), " yang tidak pernah dilihat IM; mereka tidak ditambah."] },
                { type: "code", sample: s.notifyTopics },
                { type: "p", text: ["Hanya backend anda yang menambah orang. Seseorang menyenaraikan topiknya sendiri dan boleh keluar daripada satu topik dengan token sesinya: ", c("GET /v1/notification-topics"), " memulangkan ", c("topics"), " ", c("[{topic, subscribed_at}]"), " bagi satu ", c("app"), " (lalai ", c("default"), ") mengikut susunan kunci, dan ", c("DELETE /v1/notification-topics/{app}/{topic}"), " keluar daripada satu topik (404 jika dia tiada di dalamnya). SDK Web, Android dan iOS menamakannya ", c("notificationTopics"), " dan ", c("leaveNotificationTopic"), ". Setiap perubahan diaudit dengan entiti ", c("topic"), "."] },
                { type: "code", sample: s.notificationTopics },
              ],
            },
            {
              id: "notify-broadcast",
              title: "Penghantaran topik dan siaran",
              blocks: [
                { type: "p", text: ["Sebagai ganti ", c("targets"), ", penghantaran boleh menamakan ", c("topic"), ", untuk semua orang dalam topik itu bagi ", c("app"), " pemberitahuan, atau ", c("audience"), ": ", c("customers"), " untuk semua yang log masuk melalui platform anda sebagai peminta organisasi itu, atau ", c("staff"), " untuk stafnya. Penghantaran menamakan tepat satu daripada ", c("targets"), ", ", c("topic"), " dan ", c("audience"), "; selain itu menerima 400. Orang yang dinyahdayakan dikecualikan."] },
                { type: "code", sample: s.notifyBroadcast },
                { type: "p", text: ["Penghantaran sedemikian terus menjawab dengan ", c("scheduled"), " true serta ", c("queued"), " dan ", c("skipped"), " 0. IM mengembangkannya di latar belakang, 500 orang setiap langkah, jadi khalayak yang besar tidak pernah menahan permintaan anda. Pilihan, polisi dan sandaran terpakai kepada setiap orang seperti penghantaran langsung."] },
              ],
            },
            {
              id: "notify-schedule",
              title: "Penghantaran berjadual dan pembatalan",
              blocks: [
                { type: "p", text: [c("send_at"), " (RFC 3339 dengan ofset, seperti ", c("2026-12-20T09:00:00+08:00"), ") menahan keseluruhan penghantaran sehingga masa itu, paling lama 30 hari ke hadapan; lebih lewat menerima 400. ", c("send_at"), " yang kosong atau telah berlalu menghantar sekarang. Penghantaran berjadual menjawab ", c("scheduled"), " true dengan kiraan sifar, dan ", c("ttl_seconds"), " dikira dari ", c("send_at"), "."] },
                { type: "p", text: ["Batalkan pemberitahuan dengan ", c("act"), " ", c("notify.cancel"), " di ", c("POST /v1/platform/notification-cancellations"), ": ", c("query"), " ialah ", c("{id}"), " atau ", c("{client_ref}"), ", bukan kedua-duanya. Penghantaran yang masih dalam baris gilir menjadi ", c("canceled"), " dan jadual atau pengembangan latar belakang yang belum selesai berhenti; ", c("canceled"), " dalam jawapan mengira penghantaran yang dihentikan. Penghantaran yang sudah diterima pembekal tidak ditarik balik, dan yang sedang dihantar pada saat itu mungkin masih tiba. Membatalkan sekali lagi menjawab ", c("already"), " true; pemberitahuan yang tidak dikenali menerima 404."] },
                { type: "code", sample: s.notifyCancel },
              ],
            },
            {
              id: "notify-policies",
              title: "Polisi penghantaran",
              blocks: [
                { type: "p", text: ["Polisi mengehadkan apa yang dihantar oleh organisasi. Tetapkannya dengan ", c("act"), " ", c("notify.policy"), " di ", c("POST /v1/platform/notification-policies"), ". Panggilan menggantikan keseluruhan polisi organisasi; medan yang ditinggalkan mewarisi lalai platform, dan medan yang turut ditinggalkan oleh lalai tiada had. Dengan ", c("shared"), " true panggilan menetapkan lalai platform pula, yang hanya boleh dilakukan oleh ", a("organisasi pengendali", "#operator"), " (organisasi lain menerima 403). Tanpa sebarang polisi tiada apa-apa dihadkan. Setiap perubahan diaudit dengan entiti ", c("policy"), "."] },
                { type: "table", head: ["Medan", "Peraturan", "Kesan"], rows: [
                  [[c("quiet_start"), ", ", c("quiet_end")], ["Minit selepas tengah malam tempatan, 0–1439, kedua-duanya atau tiada, tidak sama; tamat sebelum mula merentasi tengah malam (1320 dan 480 bermaksud 22:00 hingga 08:00)"], ["Kategori pemasaran sahaja. Penghantaran dalam waktu senyap menunggu sehingga ia tamat dalam zon waktu orang itu (zon perantinya, jika tiada ", c("time_zone"), ", jika tiada UTC) tanpa menggunakan cubaan, dan dilangkau dengan ", c("quiet_hours"), " jika ia tamat selepas penghantaran luput"]],
                  [[c("time_zone")], "Zon IANA, seperti Asia/Kuala_Lumpur", "Waktu senyap bagi orang yang perantinya tidak menghantar zon waktu"],
                  [[c("marketing_daily")], [c("{push, sms, email, whatsapp}"), ", setiap satu 0–1000; saluran organisasi menggantikan saluran lalai satu demi satu"], ["Pemberitahuan pemasaran bagi setiap orang, saluran dan hari UTC; push ke beberapa peranti dikira sekali. Melebihinya, penghantaran dilangkau dengan ", c("capped"), " dan beralih ke sandaran"]],
                  [[c("sms_daily")], "0–10,000,000", ["SMS bagi setiap organisasi dan hari UTC, dalam setiap kategori. Melebihinya, penghantaran dilangkau dengan ", c("tenant_cap"), " dan beralih ke sandaran"]],
                  [[c("sends_per_minute")], "0–10,000,000", ["Penghantaran platform bagi setiap organisasi dalam minit terakhir. Melebihinya, ", c("POST /v1/platform/notifications"), " menjawab 429 dengan ", c("Retry-After: 60"), " dan tidak menyimpan apa-apa"]],
                ] },
                { type: "code", sample: s.notifyPolicy },
                { type: "p", text: ["Pentadbir melihat polisi organisasi mereka sendiri dan polisi yang berkuat kuasa di ", c("GET /v1/console/notification-policy"), " (", c("{own, effective}"), "); pengendali boleh menghantar ", c("tenant"), " untuk organisasi lain."] },
                { type: "p", text: ["Pengendali juga boleh menyunting lalai platform dalam konsol: Pemberitahuan → Polisi pada organisasi platform sendiri, kemudian Sunting lalai platform. Medan kosong bermaksud tiada had. Simpan meminta sebab sepanjang 1 hingga 200 aksara serta pengesahan, dan perubahan diaudit dengan entiti ", c("policy"), " dan sumber ", c("console"), ". Polisi organisasi sendiri kekal milik mereka. API ialah ", c("PUT /v1/console/notification-policy"), " dengan ", c("{policy, reason}"), ", dan ", c("GET"), " turut mengembalikan ", c("default"), ", iaitu lalai platform itu sendiri."] },
                { type: "code", sample: s.notificationPolicy },
              ],
            },
            {
              id: "notify-status",
              title: "Status penghantaran",
              blocks: [
                { type: "p", text: [c("act"), " ", c("notify.read"), " di ", c("POST /v1/platform/notification-queries"), " dengan ", c("query"), " ", c("{client_ref}"), " atau ", c("{id}"), " memulangkan pemberitahuan, kandungannya, kiraan bagi setiap keadaan dan setiap penghantaran bagi setiap sasaran."] },
                { type: "table", head: ["Keadaan", "Maksud"], rows: [
                  [[c("queued")], "Menunggu untuk dihantar atau dicuba semula (selepas 3, 6, 12, 24 dan 48 saat; paling banyak enam cubaan)"],
                  [[c("accepted")], "Pembekal telah menerimanya. Push berhenti di sini; SMS, e-mel dan WhatsApp berubah lagi apabila pembekal melaporkan"],
                  [[c("delivered")], "Pembekal melaporkan penghantaran (SMS, e-mel, WhatsApp), atau item berada dalam peti masuk"],
                  [[c("rejected"), ", ", c("invalid_endpoint")], ["Pembekal menolaknya atau melaporkan kegagalan (", c("template_missing"), " dan ", c("template_unmapped"), " apabila tiada templat yang boleh digunakan), atau token peranti, nombor atau alamat tidak sah (peranti yang tidak sah dibuang)"]],
                  [[c("expired")], ["Tidak dihantar dalam ", c("ttl_seconds")]],
                  [[c("skipped")], ["Sebab ", c("no_endpoint"), " (tiada peranti atau alamat), ", c("opted_out"), " (dimatikan), ", c("suppressed"), " (disekat), ", c("rate_limited"), " (melebihi had alamat), ", c("no_route"), " (tiada laluan SMS bagi nombor itu), atau ", c("capped"), ", ", c("tenant_cap"), " dan ", c("quiet_hours"), " (lihat ", a("Polisi penghantaran", "#notify-policies"), ")"]],
                  [[c("canceled")], ["Dihentikan oleh ", a("pembatalan", "#notify-schedule"), " semasa masih dalam baris gilir"]],
                ] },
                { type: "p", text: ["Satu alamat menerima paling banyak ", c("notify.address_hourly"), " mesej sejam bagi setiap SMS, e-mel dan WhatsApp (10 secara lalai, dikira merentas semua organisasi); selebihnya dilangkau sebagai ", c("rate_limited"), " dan beralih ke sandaran. Rekod disimpan selama ", c("notify.record_days"), " (30 hari secara lalai); pertanyaan selepas itu menerima 404."] },
              ],
            },
            {
              id: "notify-usage",
              title: "Penggunaan harian",
              blocks: [
                { type: "p", text: ["Setiap keadaan akhir penghantaran dikira bagi setiap hari UTC, organisasi, saluran, pembekal dan wilayah kod dail, supaya anda boleh menyemak bil pembekal. Bahagian SMS dikira daripada teks: 160 aksara, atau 153 setiap bahagian apabila dipecahkan, bagi teks GSM biasa, dan 70 atau 67 bagi teks lain. Pentadbir membaca organisasi mereka sendiri di ", c("GET /v1/console/notification-usage"), " (", c("from"), " dan ", c("to"), " sebagai tarikh UTC, 30 hari secara lalai dan paling lama 400; ", c("channel"), " pilihan); pengendali boleh menghantar ", c("tenant"), ", atau ", c("*"), " untuk setiap organisasi. Kiraan disimpan selama ", c("notify.usage_days"), " (400 hari secara lalai)."] },
                { type: "code", sample: s.notificationUsage },
              ],
            },
            {
              id: "notify-preferences",
              title: "Pilihan pengguna",
              blocks: [
                { type: "p", text: "Seseorang menerima pemberitahuan apabila kategorinya dikunci; jika tidak, apabila dia menghidupkannya; jika tidak, apabila kategori itu hidup secara lalai. Bagi kategori pemasaran, suis yang mematikan semua pemasaran diutamakan. Pilihan disemak semasa pemberitahuan dibariskan dan sekali lagi sejurus sebelum dihantar, jadi mematikannya turut menghentikan apa yang masih menunggu." },
                { type: "p", text: ["Aplikasi memaparkan dan mengubah pilihan orang yang log masuk dengan token sesinya. ", c("app"), " lalai kepada ", c("default"), " dan ", c("locale"), " kepada pengepala Accept-Language. ", c("*"), " sebagai ganti kategori menukar semua kategori pemasaran; ", c("channel"), " ialah ", c("push"), ", ", c("sms"), ", ", c("email"), ", ", c("whatsapp"), " atau ", c("*"), " (lalai, semua saluran). Peti masuk mengikut pilihan ", c("*"), "."] },
                { type: "code", sample: s.notificationPreferences },
                { type: "p", text: ["Jika halaman tetapan berada dalam aplikasi anda sendiri, ubah pilihan bagi pihak orang itu dengan ", c("act"), " ", c("notify.preference"), " di ", c("POST /v1/platform/notification-preferences"), ": ", c("preference"), " ialah ", c("{target, app, category, channel, enabled}"), ", dengan ", c("target"), " ditulis seperti sasaran penghantaran."] },
              ],
            },
            {
              id: "notify-errors",
              title: "Had dan ralat",
              blocks: [
                { type: "table", head: ["Status", "Maksud"], rows: [
                  ["400", ["Tuntutan tidak sah: kategori yang tidak dikenali atau dinyahdayakan, aplikasi yang tidak dikonfigurasikan, lebih daripada 100 sasaran, ", c("ttl_seconds"), " di luar julat, kandungan melebihi 8,000 bait sebagai JSON, ", c("client_ref"), " yang bukan ASCII boleh cetak, SMS atau WhatsApp tanpa templat, saluran yang dinamakan dua kali, telefon atau e-mel langsung bagi kategori pemasaran, bukan tepat satu daripada ", c("targets"), ", ", c("topic"), " dan ", c("audience"), ", ", c("send_at"), " lebih daripada 30 hari ke hadapan, atau telefon, e-mel, templat, sekatan, topik atau polisi yang tidak sah"]],
                  ["403", "Kategori, templat atau polisi dikongsi daripada organisasi selain pengendali, atau organisasi yang dinyahdayakan"],
                  ["404", "Organisasi, pemberitahuan atau orang yang tidak dikenali (panggilan status, pembatalan, pilihan dan sekatan), atau item peti masuk atau topik yang bukan milik pemanggil"],
                  ["409", "Kategori dikunci dan tidak boleh dimatikan"],
                  ["429", ["Lebih banyak penghantaran dalam minit ini daripada ", c("sends_per_minute"), " organisasi; tiada apa-apa disimpan. Hantar semula selepas ", c("Retry-After"), " (60 saat) dengan ", c("client_ref"), " yang sama"]],
                  ["503", "Saluran yang diminta tiada pembekal dikonfigurasikan; cuba semula selepas ada"],
                ] },
              ],
            },
          ],
        },
      ],
    },
    {
      id: "clients",
      title: "SDK dan aplikasi klien",
      articles: [
        {
          id: "web-sdk",
          title: "Web SDK",
          intro: [
            { type: "p", text: "Bina antara muka sembang anda sendiri dalam halaman Web atau aplikasi H5. SDK ditulis dalam TypeScript tanpa kebergantungan selain pelayar." },
          ],
          sections: [
            {
              id: "clients-web",
              title: "Pasang",
              blocks: [
                { type: "code", sample: s.webInstall },
                { type: "p", text: ["Sajikan ", c("/v1"), " dan ", c("/connection"), " dari asal sokongan; SDK mengambil asal itu sebagai alamat asasnya."] },
              ],
            },
            {
              id: "web-init",
              title: "Mulakan",
              blocks: [
                { type: "p", text: ["Minta sesi daripada backend anda (lihat ", a("Contoh Spring Boot", "#spring-boot"), "), kemudian cipta klien dengan token tersebut. Pelawat tanpa nama sebaliknya memanggil ", c("openGuest(tenant)"), " dengan ID organisasi, jika organisasi membenarkannya."] },
                { type: "code", sample: s.sdkOpen },
              ],
            },
            {
              id: "clients-rules",
              title: "Gunakannya dengan betul",
              blocks: [
                { type: "list", items: [
                  ["Saluran masa nyata hanya menghantar isyarat penyegerakan, bukan kandungan. Apabila menerima isyarat, bersambung atau bersambung semula, ambil ", c("history(id, after)"), " dari jujukan terakhir yang dipaparkan dan buang pendua mengikut jujukan."],
                  "Mencipta perbualan, menghantar mesej dan memuat naik lampiran memerlukan kunci permintaan (UUID). Cubaan semula mesti menggunakan kunci yang sama; pelayan menulis sekali sahaja.",
                  "Sesi peminta sah selama 1 jam. Minta sesi baharu daripada backend anda sebelum tamat; sejarah kekal.",
                  [c("markRead(id, sequence)"), " selepas memaparkan mesej baharu, supaya ejen melihat Dibaca."],
                  "Lampiran sehingga 10 MiB; nota suara dalam WebM, Ogg, MP4, MP3, WAV atau AAC.",
                  ["Hentikan pemerhatian apabila halaman tersembunyi; perhati semula dan kejar ketinggalan apabila ia kembali. ", c("pageContext()"), " melaporkan halaman, bahasa dan zon waktu untuk ejen."],
                ] },
              ],
            },
          ],
        },
        {
          id: "android",
          title: "SDK Android",
          sections: [
            {
              id: "clients-android",
              title: "Integrasi",
              blocks: [
                { type: "list", items: [
                  ["Memerlukan JDK 17 dan Android SDK 36. ", c(":sdk:assembleRelease"), " membina AAR; juga bergantung pada ", c("centrifuge-java 0.8.1"), "."],
                  ["Untuk panggilan dan makluman mesej, tambah ", c("google-services.json"), " (FCM) ke aplikasi."],
                ] },
              ],
            },
            {
              id: "android-init",
              title: "Mulakan dan gunakan",
              blocks: [
                { type: "list", items: [
                  "Panggilan SDK adalah menyekat: jalankan pada benang pekerja. Panggilan balik watch berjalan pada benang masa nyata, jadi tukar ke benang utama untuk mengemas kini UI.",
                  [c("resumeRequester(token)"), " menyemak sesi daripada backend anda; ", c("authenticated(session)"), " memberikan klien. Panggil ", c("registerDevice"), " selepas log masuk untuk pemberitahuan tolak."],
                  "Tutup pemerhatian dalam onStop dan kejar ketinggalan dalam onStart.",
                ] },
                { type: "code", sample: s.androidClient },
              ],
            },
          ],
        },
        {
          id: "ios",
          title: "SDK iOS",
          sections: [
            {
              id: "clients-ios",
              title: "Integrasi",
              blocks: [
                { type: "list", items: [
                  "Memerlukan Xcode 26.1 dan Swift 6.2, iOS 16 atau macOS 13 ke atas. Tambah Swift Package tempatan (direktori ios) dan pautkan SevenLinkSupport.",
                  "Makluman mesej menggunakan APNs, panggilan menggunakan PushKit dengan CallKit; konfigurasi APNs pelayan mesti menggunakan bundle ID yang sama.",
                ] },
              ],
            },
            {
              id: "ios-init",
              title: "Mulakan dan gunakan",
              blocks: [
                { type: "list", items: [
                  [c("resumeRequester(token:)"), " menyemak sesi daripada backend anda; ", c("authenticated(_:)"), " memberikan klien. Panggil ", c("registerDevice"), " selepas log masuk."],
                  [c("watch()"), " memulangkan objek yang perlu dipegang semasa di latar depan; panggil ", c("close()"), " di latar belakang dan kejar ketinggalan apabila kembali."],
                ] },
                { type: "code", sample: s.iosClient },
              ],
            },
          ],
        },
        {
          id: "desktop",
          title: "Aplikasi desktop",
          sections: [
            {
              id: "clients-desktop",
              title: "Bina dan konfigurasikan",
              blocks: [
                { type: "p", text: ["Aplikasi desktop ialah cangkerang Electron yang memuatkan meja kerja Web, dengan ciri, kotak pasir dan pengasingan konteks yang sama. Tetapkan ", c("IM_DESKTOP_URL"), " kepada penempatan anda dan jalankan ", c("npm run package"), " pada sistem sasaran untuk membina pemasang."] },
                { type: "code", sample: s.desktopClient },
                { type: "p", text: ["Ejen menggunakannya sama seperti ", a("meja kerja ejen", "#workbench"), "."] },
              ],
            },
          ],
        },
      ],
    },
    {
      id: "daily-use",
      title: "Penggunaan harian",
      articles: [
        {
          id: "visitor",
          title: "Halaman sokongan pelawat",
          sections: [
            {
              id: "visitor-start",
              title: "Mulakan perbualan",
              blocks: [
                { type: "steps", items: [
                  ["Pelanggan yang log masuk tiba dari platform anda melalui pautan ", c("#handoff="), " dan terus berada dalam perbualannya sendiri."],
                  ["Pelawat tanpa nama membuka ", c("/?tenant=<organization ID>"), " dan memilih \"Teruskan sebagai pelawat\", jika organisasi membenarkan pelawat tanpa nama."],
                  "Masukkan subjek dan pilih \"Perbualan baharu\". Perbualan menunggu dalam giliran sehingga ejen mengambilnya.",
                ] },
              ],
            },
            {
              id: "visitor-waiting",
              title: "Semasa menunggu",
              blocks: [
                { type: "list", items: [
                  "Sepanduk menunjukkan kedudukan dalam giliran, bilangan orang yang menunggu dan anggaran masa menunggu.",
                  "\"Tiada ejen tersedia sekarang\" dipaparkan apabila tiada sesiapa yang menerima sembang.",
                  ["Bot menghantar ucapan alu-aluan dan mungkin mencadangkan sehingga 3 artikel pangkalan pengetahuan yang diterbitkan. Mesej bot membawa label ", b("Bot"), "."],
                ] },
              ],
            },
            {
              id: "visitor-leave-message",
              title: "Tinggalkan mesej",
              blocks: [
                { type: "p", text: "Daripada menunggu, pelawat boleh meninggalkan mesej dengan e-mel atau nombor telefon. Selepas penantian yang panjang (15 minit secara lalai), bot menawarkannya sekali. Perbualan kekal dalam gilirannya dan tidak sekali-kali ditutup sebagai ditinggalkan." },
              ],
            },
            {
              id: "visitor-end",
              title: "Ejen menyertai dan penutupan",
              blocks: [
                { type: "list", items: [
                  "Apabila ejen mengambil perbualan, bot menghantar \"Seorang ejen telah menyertai\".",
                  "Mana-mana pihak boleh menutupnya. Pelawat yang berada di luar talian semasa menunggu ditutup sebagai ditinggalkan selepas 10 minit secara lalai.",
                ] },
              ],
            },
            {
              id: "queue-calculations",
              title: "Cara angka giliran dikira",
              blocks: [
                { type: "list", items: [
                  [b("Kedudukan"), ": 1 + perbualan menunggu yang dicipta lebih awal dalam organisasi dan giliran yang sama."],
                  [b("Masa pengendalian"), ": purata (ditutup − pertama kali ditugaskan) dalam 24 jam terakhir; 300 saat jika kurang daripada 3."],
                  [b("Anggaran masa menunggu"), ": ceil(kedudukan ÷ ejen yang menerima) × masa pengendalian, dalam minit penuh."],
                ] },
                { type: "code", sample: s.queueStatus, caption: "GET /v1/conversations/{id}/queue" },
              ],
            },
          ],
        },
        {
          id: "workbench",
          title: "Meja kerja ejen",
          sections: [
            {
              id: "workbench-start",
              title: "Log masuk dan terima sembang",
              blocks: [
                { type: "steps", items: [
                  "Tiba dari platform anda melalui pautan #handoff=, atau log masuk dengan \"Log masuk staf\" (organisasi, nama pengguna dan kata laluan).",
                  "Pilih \"Mula terima sembang\". Ketersediaan luput 45 saat selepas tab ditutup.",
                  "Pilih \"Jeda sembang baharu\" untuk menyelesaikan perbualan semasa tanpa menerima yang baharu.",
                ] },
                { type: "p", text: "Perbualan layak yang paling lama diberikan kepada ejen yang tersedia dan masih mempunyai kapasiti. Anda juga boleh menekan \"Ambil perbualan\" pada perbualan yang menunggu." },
              ],
            },
            {
              id: "workbench-conversation",
              title: "Mengendalikan perbualan",
              blocks: [
                { type: "list", items: [
                  "Pindah kepada ejen lain; dalam giliran bernama, hanya kepada ahlinya.",
                  "Panel pelawat: lokasi, peranti, bahasa, halaman dan item, status log masuk, atribut yang disahkan, status dalam talian dan butiran hubungan bagi mesej yang ditinggalkan.",
                  "Lampiran sehingga 10 MiB dan nota suara sehingga 60 saat, dipratonton di tempat.",
                  "Pangkalan pengetahuan: cari artikel yang diterbitkan dan masukkan satu ke dalam balasan anda.",
                  "Tiket dengan tugasan, keutamaan, nota dalaman dan SLA; tiket yang telah diselesaikan boleh dibuka semula.",
                ] },
              ],
            },
            {
              id: "admin-staff",
              title: "Staf, giliran dan syif (pentadbir)",
              blocks: [
                { type: "list", items: [
                  "\"Urus staf\": jemput mengikut nama pengguna (kod sekali guna yang sah selama 24 jam) atau nyahaktifkan akses. Dengan platform, staf datang daripadanya.",
                  "\"Urus giliran\": cipta giliran bernama dan tambah atau keluarkan ahli; tetapkan sasaran SLA dan eskalasi automatik.",
                  "Jadual staf: syif mingguan dalam UTC; Kapasiti sembang: bilangan maksimum perbualan aktif bagi setiap ejen.",
                  "Laporan: laporan operasi bagi setiap giliran dan julat tarikh.",
                ] },
              ],
            },
            {
              id: "workbench-more",
              title: "Hubungi sokongan platform",
              blocks: [
                { type: "p", text: "Ejen kedai yang mempunyai organisasi induk boleh menghubunginya: \"Hubungi sokongan platform\" membuka perbualan platform dalam tetingkap baharu sebagai peminta peniaga. Benarkan tetingkap timbul untuk laman sokongan." },
              ],
            },
          ],
        },
        {
          id: "console",
          title: "Konsol operasi",
          intro: [
            { type: "p", text: ["Konsol di ", a("/console", "/console"), " menunjukkan keadaan langsung dan angka bergulir 24 jam. Pentadbir membukanya dari platform anda dengan ", c("#handoff="), ", atau log masuk."] },
          ],
          sections: [
            {
              id: "console-access",
              title: "Siapa melihat apa",
              blocks: [
                { type: "table", head: ["Peranan", "Akses"], rows: [
                  ["Pentadbir organisasi", "Papan pemuka langsung dan Tetapan giliran bagi organisasi mereka, serta angka anak langsungnya"],
                  ["Pengendali platform", "Setiap organisasi, gambaran keseluruhan platform, tetapan masa jalan dan sejarah perubahan, serta Integrasi"],
                  ["Staf lain dan peminta", "Tiada akses"],
                ] },
              ],
            },
            {
              id: "console-live",
              title: "Papan pemuka langsung",
              blocks: [
                { type: "list", items: [
                  "Menunggu (dengan penantian paling lama), aktif, ejen yang menerima, pengguna dalam talian dan mesej sesaat.",
                  "Perbualan bagi 50 giliran paling sibuk yang mempunyai perbualan terbuka, 24 jam terakhir, ejen dengan beban mereka, dan pengguna dalam talian mengikut peranan. Halaman ini menyegar setiap 5 saat.",
                  "Penggera: tiada ejen yang menerima, penantian panjang, pelanggaran respons pertama, beban tinggi, pengabaian dan masalah masa nyata.",
                  "Trend sepanjang 1, 6 atau 24 jam; jurang bermaksud minit itu tidak disampel.",
                ] },
              ],
            },
            {
              id: "queue-settings",
              title: "Tetapan giliran dan pelawat tanpa nama",
              blocks: [
                { type: "p", text: "Pentadbir menetapkan lalai organisasi dan mengatasinya bagi setiap giliran: tawaran meninggalkan mesej, pengabaian, bot dihidupkan atau dimatikan, dan balasan automatik. 0 mematikan pemasa. Dengan platform, suis Pelawat tanpa nama menentukan sama ada orang yang belum log masuk boleh bersembang." },
                { type: "p", text: "Lalai organisasi berada di atas. Di bawahnya, setiap giliran ialah satu baris dengan nama dan apa yang ditetapkannya sendiri, atau \"Menggunakan lalai organisasi\". Organisasi boleh mempunyai beribu-ribu giliran, jadi senarai dimuatkan 50 pada satu masa: cari mengikut mana-mana bahagian nama, pilih Disesuaikan untuk melihat giliran yang mempunyai nilai sendiri sahaja, dan gunakan Muat lagi untuk 50 seterusnya. Sunting membuka giliran dalam panel sisi (skrin penuh pada telefon); medan yang dibiarkan kosong menggunakan lalai organisasi." },
                { type: "p", text: "Alu-aluan dan teks tiada ejen boleh ditulis dalam bahasa Cina, Inggeris dan Melayu. Pelawat menerima bahasa perbualan mereka bermula; bahasa lain menerima bahasa Inggeris. Bahasa yang dibiarkan kosong menggunakan lalai organisasi, kemudian lalai sistem daripada tetapan masa jalan, kemudian teks terbina dalam. Aplikasi menghantar bahasa sebagai context.locale semasa memulakan perbualan: bahasa yang dipilih pengguna, jika tiada, bahasa peranti." },
                { type: "table", head: ["Tetapan masa jalan", "Lalai", "Maksud"], rows: [
                  [[c("queue.abandon_minutes")], "10", "Tutup perbualan yang menunggu selepas peminta berada di luar talian selama tempoh ini (0–1440)"],
                  [[c("queue.message_minutes")], "15", "Tawarkan untuk meninggalkan mesej selepas menunggu selama tempoh ini (0–1440)"],
                  [[c("queue.bot")], "true", "Bot dihidupkan atau dimatikan"],
                ] },
                { type: "code", sample: s.queuePolicy },
              ],
            },
            {
              id: "console-overview",
              title: "Gambaran keseluruhan platform",
              blocks: [
                { type: "p", text: "Pengendali melihat jumlah merentas organisasi, replika dengan sambungannya, prob kebergantungan, outbox penghantaran dan suapan GeoIP, dengan penggera bagi setiap satu." },
              ],
            },
            {
              id: "console-settings",
              title: "Tetapan masa jalan dan sejarah perubahan",
              blocks: [
                { type: "list", items: [
                  "Pengendali menukar had, tangkapan IP pelawat, GeoIP, tempoh simpanan dan nilai lalai giliran tanpa mula semula; setiap replika menggunakan perubahan dalam masa 5 saat.",
                  "Simpan dan Set semula memerlukan sebab sepanjang 1 hingga 200 aksara; simpanan berdasarkan semakan lama ditolak, jadi dua pengendali tidak boleh menulis ganti perubahan satu sama lain.",
                  ["Tetapan rahsia hanya boleh ditulis dan memerlukan ", c("IM_SETTINGS_KEY"), "."],
                  "Sejarah perubahan menyenaraikan setiap perubahan dengan nilai lama dan baharu (rahsia disembunyikan), sebab, pengendali dan masa.",
                ] },
              ],
            },
            {
              id: "console-integrations",
              title: "Integrasi (pembekal pemberitahuan)",
              blocks: [
                { type: "p", text: ["Pengendali mengkonfigurasikan pembekal pemberitahuan di ", a("/console/integrations", "/console/integrations"), " tanpa menyunting ", c("IM_PUSH_CONFIG"), " dan memulakan semula. Tab: Aplikasi tolak, SMS, Laluan SMS, E-mel, WhatsApp dan Perubahan. Pentadbir organisasi tidak melihat halaman ini."] },
                { type: "list", items: [
                  ["Aplikasi tolak: APNs (ID kunci, ID pasukan, topic, PushKit, sandbox) dan FCM (ID projek), masing-masing dengan suis. Muat naik kunci ", c(".p8"), " dan JSON akaun perkhidmatan (paling banyak 64 KB) atau tampal teksnya; konsol tidak menerima laluan fail."],
                  ["SMS: satu akaun Aliyun atau OneWaySMS bagi setiap nama pembekal. Laluan SMS: awalan kod dail 1–8 digit kepada pembekal yang didayakan, dan ", c("*"), " untuk semua nombor lain. Pembekal yang disimpan sebelum sebarang laluan wujud tidak menghantar."],
                  "E-mel: get laluan mel HTTP (URL, token, alamat pengirim, domain Message-ID, URL awam). WhatsApp: ID nombor telefon, token akses, rahsia aplikasi dan token pengesahan.",
                  "Rahsia hanya boleh ditulis: ia menunjukkan Ditetapkan atau Tidak ditetapkan dan diganti dengan menaip atau memuat naik nilai baharu. Ia tidak pernah dikembalikan.",
                  "Uji menghantar satu pemberitahuan tolak, SMS, mesej WhatsApp atau e-mel dengan nilai dalam borang, sama ada disimpan atau tidak. Tiada apa-apa disimpan; ujian itu direkodkan.",
                  ["Simpan, suis Didayakan dan Set semula meminta sebab sepanjang 1 hingga 200 aksara serta pengesahan; simpanan berdasarkan semakan lama ditolak. Perubahan menyenaraikan setiap simpanan, penyahdayaan, set semula dan ujian dengan pengendali, sebab dan dokumen dengan rahsia sebagai ", c("***"), "."],
                  "Setiap replika menggunakan perubahan yang disimpan dalam masa 5 saat tanpa mula semula; penghantaran yang sedang berjalan selesai dengan pembekal yang digunakan ketika ia bermula.",
                ] },
                { type: "steps", items: [
                  "Simpan pembekal SMS atau get laluan mel. Kunci laporan penghantarannya dijana pada simpanan pertama.",
                  ["Salin URL laporan penghantaran daripada penyuntingnya: ", c("/v1/notification-callbacks/sms/{provider}/{key}"), " atau ", c("/v1/notification-callbacks/email/{key}"), " selepas alamat konsol, yang mesti asal https awam pelayan ini."],
                  ["Tampalkannya di pembekal; tempatnya disenaraikan di bawah ", a("SMS, e-mel dan WhatsApp", "#channels-messaging"), ". URL ini mengandungi kunci: kongsikan dengan pembekal itu sahaja."],
                  "Putar kunci (dengan sebab) menggantikan kunci. URL lama berhenti berfungsi serta-merta, jadi tampalkan URL baharu di pembekal dengan segera.",
                ] },
                { type: "table", head: ["Pemboleh ubah", "Kesan pada halaman"], rows: [
                  [[c("IM_SETTINGS_KEY")], "Wajib untuk menyimpan: ia menyulitkan rahsia. Tanpanya halaman hanya boleh dibaca dengan notis, dan ujian masih berfungsi. Gunakan kunci yang sama pada setiap replika; jika rahsia yang disimpan tidak lagi dapat dinyahsulit, item ditanda tidak boleh dibaca, nilai persekitaran kekal berkuat kuasa, dan setiap rahsia perlu dimasukkan semula."],
                  [[c("IM_PUSH_CONFIG")], ["Nilai permulaan setiap item (sumber Persekitaran). Nilai konsol mengatasi item itu; Tetapkan semula kepada nilai persekitaran membuang nilai konsol. Item yang hanya wujud dalam konsol akan dibuang. Lihat ", a("E-mel, pemberitahuan tolak dan panggilan", "#channels"), "."]],
                  [[c("IM_CONSOLE_LOCK")], ["Jenis yang dipisahkan koma dan dikekalkan dalam persekitaran: ", c("push"), ", ", c("sms"), " (dengan laluannya), ", c("sms_routes"), ", ", c("email"), ", ", c("whatsapp"), ". Jenis yang dikunci hanya boleh dibaca (simpan dan set semula menjawab 409) dan nilai konsol yang disimpan diabaikan; ujian masih berfungsi. Jenis yang tidak dikenali menghentikan pelayan semasa dimulakan."]],
                ] },
                { type: "note", tone: "note", text: ["URL laporan v2.1.0 ", c("/v1/notification-callbacks/aliyun/{key}"), " dan ", c("/onewaysms/{key}"), ", dengan ", c("sms.callback_key"), " dikongsi daripada ", c("IM_PUSH_CONFIG"), ", masih berfungsi tetapi lapuk. Simpan setiap pembekal dalam Integrasi dan tukar pembekal kepada URLnya sendiri."] },
              ],
            },
            {
              id: "console-storage",
              title: "Storan mesej dan tempoh simpanan",
              blocks: [
                { type: "p", text: "Perbualan ditutup yang lebih lama dipindahkan ke fail termampat dalam storan objek, jadi saiz pangkalan data kekal stabil; sejarah dan carian membaca arkib secara telus." },
                { type: "table", head: ["Tetapan masa jalan", "Lalai", "Maksud"], rows: [
                  [[c("archive.hot_days")], "90", "Pindahkan perbualan ke arkib selepas sekian hari ia ditutup (7–3650)"],
                  [[c("archive.retention_months")], "24", "Padam perbualan, mesej, lampiran dan arkibnya selepas sekian bulan ia ditutup; 0 menyimpan semuanya (0–600)"],
                  [[c("archive.client_ip_days")], "90", "Kosongkan alamat IP pelawat selepas sekian hari perbualan bermula; butiran pelawat lain kekal; 0 menyimpannya (0–3650)"],
                  [[c("notify.record_days")], "30", "Padam pemberitahuan backend anda, bersama penghantaran dan cubaan pembekalnya, selepas sekian hari ia dihantar; 0 menyimpannya (0–3650)"],
                  [[c("notify.im_record_days")], "7", "Padam rekod pemberitahuan tolak bagi mesej dan panggilan sokongan selepas sekian hari ia dibariskan; 0 menyimpannya (0–3650)"],
                  [[c("notify.audit_days")], "180", "Padam peristiwa audit pemberitahuan selepas sekian hari perubahan dibuat; 0 menyimpannya (0–3650)"],
                  [[c("notify.inbox_days")], "90", "Padam item peti masuk dalam aplikasi selepas sekian hari ia tiba; 0 menyimpannya (0–3650)"],
                  [[c("notify.usage_days")], "400", "Padam kiraan penggunaan harian pemberitahuan selepas sekian hari; 0 menyimpannya (0–3650)"],
                  [[c("notify.address_hourly")], "10", "Mesej SMS, e-mel atau WhatsApp paling banyak yang diterima satu alamat sejam bagi setiap saluran, merentas organisasi (1–1000); bukan tempoh simpanan"],
                ] },
                { type: "note", tone: "warning", text: "Pemadaman selepas tempoh simpanan tidak boleh dibuat asal." },
              ],
            },
            {
              id: "console-notifications",
              title: "Rekod dan audit pemberitahuan",
              blocks: [
                { type: "p", text: "Setiap pemberitahuan, setiap penghantaran ke peranti, alamat atau peti masuk dan setiap cubaan pembekal direkodkan, dan setiap perubahan pada peranti, kategori, pilihan, pemberitahuan, kenalan, templat, sekatan, topik dan dasar diaudit dengan nilai sebelum dan selepas, sumber dan siapa yang membuatnya. Token peranti hanya menunjukkan empat aksara terakhirnya, nombor telefon empat digit terakhirnya dan alamat e-mel domainnya. Konsol memaparkannya di bawah Pemberitahuan (rekod, penghantaran, audit, penggunaan dan dasar); data yang sama ada dalam API konsol dengan sesi pentadbir." },
                { type: "table", head: ["Titik akhir", "Senarai"], rows: [
                  [[c("GET /v1/console/notifications"), ", ", c("/{id}")], ["Pemberitahuan backend anda dengan kiraan bagi setiap keadaan; satu pemberitahuan menunjukkan kandungannya dan penghantaran setiap orang. Penapis: ", c("from"), ", ", c("to"), ", ", c("category")]],
                  [[c("GET /v1/console/notification-deliveries"), ", ", c("/{id}")], ["Penghantaran daripada setiap sumber (", c("im_message"), ", ", c("im_call"), ", ", c("business"), "); satu penghantaran menunjukkan setiap cubaan pembekal. Penapis: ", c("state"), ", ", c("channel"), ", ", c("source"), ", masa"]],
                  [[c("GET /v1/console/notification-audit")], ["Perubahan, ditapis mengikut ", c("entity"), ", ", c("source"), " dan masa"]],
                  [[c("GET /v1/console/notification-usage")], ["Kiraan harian bagi setiap saluran, pembekal dan wilayah: lihat ", a("Penggunaan harian", "#notify-usage")]],
                ] },
                { type: "code", sample: s.notificationRecords },
                { type: "p", text: ["Masa dalam RFC 3339. Senarai memulangkan sehingga ", c("limit"), " item (paling banyak 100) dan kursor ", c("next"), ". Pentadbir hanya melihat organisasi mereka sendiri, bukan organisasi anaknya, kerana rekod menamakan orang dan membawa kandungan; pengendali boleh menghantar ", c("tenant"), ". Tempoh rekod disimpan ditetapkan di bawah ", a("Storan mesej dan tempoh simpanan", "#console-storage"), "."] },
              ],
            },
          ],
        },
      ],
    },
    {
      id: "maintenance",
      title: "Penyelenggaraan dan keselamatan",
      articles: [
        {
          id: "monitoring",
          title: "Pemantauan",
          sections: [
            {
              id: "monitoring-setup",
              title: "Titik akhir metrik",
              blocks: [
                { type: "p", text: ["Tetapkan ", c("IM_METRICS_ADDR"), " untuk menyajikan metrik Prometheus di ", c("/metrics"), " pada pendengar dalaman yang berasingan. Gerbang awam tidak memproksinya; kikis setiap replika secara terus."] },
                { type: "p", text: [c("deploy/monitoring"), " mengandungi ", c("prometheus.yml"), " (konfigurasi pengikisan), ", c("alerts.yml"), " (peraturan amaran dengan ujian promtool) dan ", c("dashboard.json"), " (papan pemuka Grafana)."] },
                { type: "code", sample: s.prometheus },
              ],
            },
            {
              id: "monitoring-metrics",
              title: "Metrik",
              blocks: [
                { type: "table", head: ["Metrik", "Jenis", "Label", "Maksud"], rows: [
                  [[c("http_server_requests_total")], "counter", "method, route, status", "Permintaan HTTP mengikut corak penghala"],
                  [[c("http_server_request_duration_seconds")], "histogram", "method, route, status", "Tempoh permintaan HTTP"],
                  [[c("im_http_request_duration_seconds")], "histogram", "operation, status", "Tempoh permintaan API mengikut operasi"],
                  [[c("im_dependency_up")], "gauge", "dependency", "Sama ada prob kebergantungan terkini berjaya"],
                  [[c("im_realtime_outbox_pending")], "gauge", "—", "Kedalaman outbox kongsi (gunakan max merentas replika)"],
                  [[c("im_realtime_outbox_oldest_seconds")], "gauge", "—", "Umur entri outbox paling lama"],
                  [[c("im_websocket_connections")], "gauge", "—", "Sambungan masa nyata yang disahkan pada replika"],
                  [[c("im_websocket_limited_total")], "counter", "—", "Jabat tangan, sambungan dan arahan yang ditolak oleh had"],
                  [[c("im_websocket_tenant_connections")], "gauge", "tenant", ["Sambungan bagi setiap organisasi, hanya apabila ", c("metrics.tenant_labels"), " dihidupkan"]],
                ] },
                { type: "p", text: "Nisbah ralat 5xx:" },
                { type: "code", sample: s.errorRatio },
              ],
            },
          ],
        },
        {
          id: "server-security",
          title: "Keselamatan dan tempoh simpanan data",
          sections: [
            {
              id: "security-limits",
              title: "Had kadar dan kuota",
              blocks: [
                { type: "table", head: ["Perkara", "Had seminit"], rows: [
                  ["Sesi tetamu bagi setiap alamat", "30"],
                  ["Log masuk staf bagi setiap alamat / setiap akaun dari satu alamat / setiap akaun keseluruhan", "12 / 10 / 100"],
                  ["Pelawat tanpa nama: bacaan / tulisan bagi setiap sesi", "240 / 120"],
                  ["Pelawat tanpa nama: perbualan baharu bagi setiap sesi / setiap alamat", "10 / 30"],
                  ["Pelawat tanpa nama: lampiran bagi setiap sesi", "10"],
                  ["Jabat tangan WebSocket bagi setiap alamat dan replika", "60 (masa jalan)"],
                ] },
                { type: "p", text: "Alamat IPv6 dikira mengikut rangkaian /64 mereka. Mana-mana permintaan API boleh dijawab dengan HTTP 429 Too Many Requests apabila had dicapai: tunggu bilangan saat dalam pengepala Retry-After, kemudian cuba lagi." },
              ],
            },
            {
              id: "security-guests",
              title: "Pelawat tanpa nama",
              blocks: [
                { type: "p", text: "Dengan platform, pelanggan datang dalam keadaan log masuk melaluinya, jadi sembang tanpa nama ditutup bagi setiap organisasi sehingga pentadbirnya menghidupkan Pelawat tanpa nama dalam konsol (Tetapan giliran). Organisasi yang ditutup menjawab seperti organisasi yang tidak dikenali. Tanpa platform, sembang tanpa nama sentiasa dibuka." },
              ],
            },
            {
              id: "security-retention",
              title: "Tempoh simpanan data peribadi",
              blocks: [
                { type: "table", head: ["Data", "Disimpan selama", "Tetapan"], rows: [
                  ["Perbualan yang ditutup bersama mesej dan lampiran", "24 bulan", [c("archive.retention_months")]],
                  ["Alamat IP pelawat", "90 hari", [c("archive.client_ip_days")]],
                  ["Pemberitahuan dari backend anda bersama penghantarannya", "30 hari", [c("notify.record_days")]],
                  ["Rekod pemberitahuan tolak bagi mesej dan panggilan sokongan", "7 hari", [c("notify.im_record_days")]],
                  ["Jejak audit pemberitahuan", "180 hari", [c("notify.audit_days")]],
                  ["Item peti masuk dalam aplikasi", "90 hari", [c("notify.inbox_days")]],
                  ["Kiraan penggunaan harian pemberitahuan", "400 hari", [c("notify.usage_days")]],
                  ["Nombor telefon dan alamat e-mel yang ditetapkan backend anda untuk pemberitahuan", "Sehingga backend anda mengosongkannya atau membatalkan orang itu", "—"],
                  ["Peranti pemberitahuan tolak", "90 hari selepas pendaftaran terakhir, atau sehingga log keluar", "—"],
                  ["Pembilang had kadar", "Beberapa minit", "—"],
                ] },
                { type: "p", text: "Tempoh simpanan berjalan setiap sepuluh minit pada satu replika, juga tanpa storan objek. Perbualan dengan tiket yang belum diselesaikan tidak akan dipadam. Persetujui tempoh dengan kewajipan perlindungan data anda (PDPA) sebelum mengubahnya." },
              ],
            },
            {
              id: "security-tokens",
              title: "Sesi dan pautan",
              blocks: [
                { type: "list", items: [
                  "Token sesi adalah rawak, disimpan hanya sebagai cincangan, dan tidak sekali-kali diletakkan dalam pautan. Halaman dibuka dengan kod sekali guna yang berfungsi sekali sahaja, dalam masa satu minit.",
                  "Log keluar atau pembatalan menamatkan sesi dan sambungan langsung orang tersebut pada setiap replika.",
                  "Menyahdayakan organisasi menamatkan segala-galanya di bawahnya.",
                ] },
              ],
            },
          ],
        },
        {
          id: "troubleshooting",
          title: "Penyelesaian masalah",
          sections: [
            {
              id: "troubleshooting-common",
              title: "Masalah biasa",
              blocks: [
                { type: "table", head: ["Gejala", "Punca dan pembetulan"], rows: [
                  ["Pelayan berhenti dengan ralat sijil semasa bermula", ["Pangkalan data berada pada hos lain dan sijilnya tidak dapat disahkan. Tetapkan ", c("IM_MYSQL_TLS_CA_FILE"), " kepada CA, atau ", c("IM_MYSQL_TLS=off"), " dalam rangkaian peribadi yang dipercayai."]],
                  ["\"migrate database\" gagal semasa permulaan", ["Akaun tidak boleh mengubah jadual. Tetapkan ", c("IM_MIGRATE_DSN"), " kepada akaun yang boleh."]],
                  [["401 daripada ", c("platform/sessions")], ["Tandatangan, ID kunci, audiens atau tempoh tamat salah, atau jti sudah digunakan. Semak jam pelayan dan pastikan ", c("IM_PLATFORM_JWKS_URL"), " menyiarkan kunci yang digunakan backend anda untuk menandatangani."]],
                  ["\"Pautan ini telah tamat tempoh atau sudah digunakan\"", "Kod sekali guna berusia lebih daripada seminit atau telah dibuka sebelum ini. Buka sokongan semula dari platform."],
                  ["Tetamu mendapat \"tidak ditemui\" untuk sesebuah organisasi", "Dengan platform, sembang tanpa nama ditutup sehingga pentadbir organisasi menghidupkan Pelawat tanpa nama."],
                  ["429 Too Many Requests", ["Had kadar; cuba semula selepas bilangan saat dalam pengepala Retry-After. Jika setiap klien dihadkan serentak, alamat proksi tiada dalam ", c("IM_TRUSTED_PROXY_CIDRS"), "."]],
                  ["Tiada kemas kini langsung, \"Masa nyata tidak tersedia\" dalam konsol", ["Redis tidak dikonfigurasikan atau tidak dapat dicapai (", c("IM_REDIS_URL"), ")."]],
                  [[c("/docs"), " mengembalikan 404"], ["Dokumen API dimatikan dengan ", c("IM_API_DOCS=off"), "."]],
                  ["Trend kosong sejurus selepas permulaan", "Sampel diambil sekali seminit; titik pertama muncul selepas satu atau dua minit."],
                  ["\"Hubungi sokongan platform\" tidak berbuat apa-apa", "Pelayar menyekat tetingkap baharu. Benarkan tetingkap timbul untuk laman sokongan."],
                ] },
              ],
            },
          ],
        },
      ],
    },
    {
      id: "reference",
      title: "Rujukan",
      articles: [
        {
          id: "server-config",
          title: "Konfigurasi",
          intro: [
            { type: "p", text: ["Konfigurasi ialah pemboleh ubah persekitaran. Hanya pangkalan data diperlukan; yang lain mempunyai nilai lalai. Tetapan bertanda ", b("masa jalan"), " juga boleh ditukar dalam konsol tanpa mula semula; nilai konsol mengatasi persekitaran."] },
          ],
          sections: [
            {
              id: "config-required",
              title: "Pangkalan data",
              blocks: [
                { type: "table", head: ["Pemboleh ubah", "Lalai", "Maksud"], rows: [
                  [[c("IM_MYSQL_DSN")], "wajib", ["Sambungan MySQL 8.4, contohnya ", c("im:password@tcp(db.example:3306)/im")]],
                  [[c("IM_MYSQL_TLS")], [c("verify")], ["Pelayan pada hos lain dicapai melalui TLS dengan sijilnya disahkan. ", c("off"), " membenarkan teks biasa; gunakannya hanya dalam rangkaian peribadi yang dipercayai."]],
                  [[c("IM_MYSQL_TLS_CA_FILE")], "akar sistem", "Fail PEM bagi CA peribadi, seperti pihak berkuasa sijil RDS"],
                  [[c("IM_MIGRATE_DSN")], [c("IM_MYSQL_DSN")], "Akaun yang mengubah jadual. Dengannya, akaun dalam IM_MYSQL_DSN tidak memerlukan hak skema"],
                  [[c("IM_AUTO_MIGRATE")], [c("on")], [c("off"), " hanya membuat migrasi dengan ", c("7link-im migrate")]],
                ] },
              ],
            },
            {
              id: "config-recommended",
              title: "Disyorkan",
              blocks: [
                { type: "table", head: ["Pemboleh ubah", "Lalai", "Maksud"], rows: [
                  [[c("IM_REDIS_URL"), ", ", c("IM_REDIS_PREFIX")], "tiada", ["Kemas kini langsung, kehadiran dan pengabaian giliran merentas replika (", c("redis://"), ", ", c("rediss://"), ", ", c("redis+cluster://"), ")"]],
                  [[c("IM_PLATFORM_JWKS_URL")], "tiada", "Alamat HTTPS kunci awam platform anda; menghidupkan integrasi platform"],
                  [[c("IM_S3_ENDPOINT"), ", ", c("IM_S3_BUCKET"), ", ", c("IM_S3_ACCESS_KEY"), ", ", c("IM_S3_SECRET_KEY")], "tiada", ["Lampiran dan arkib mesej (", c("IM_S3_REGION"), ", ", c("IM_S3_SESSION_TOKEN"), " pilihan)"]],
                  [[c("IM_TRUSTED_PROXY_CIDRS")], "tiada", ["Proksi yang dibenarkan menghantar ", c("X-Forwarded-For"), ". Senaraikan setiap gerbang dan pengimbang beban, atau semua klien berkongsi satu had kadar"]],
                  [[c("IM_SETTINGS_KEY")], "tiada", ["32 bait dalam base64; menyulitkan tetapan masa jalan yang rahsia dan rahsia pembekal yang disimpan dalam ", a("Integrasi", "#console-integrations"), ", yang tidak boleh disimpan tanpanya"]],
                ] },
              ],
            },
            {
              id: "config-optional",
              title: "Pilihan",
              blocks: [
                { type: "table", head: ["Pemboleh ubah", "Lalai", "Maksud"], rows: [
                  [[c("IM_HTTP_ADDR")], [c("127.0.0.1:8080")], "Alamat dengar"],
                  [[c("IM_OPERATOR_TENANT")], "organisasi persediaan atau platform", "Organisasi yang pentadbirnya ialah pengendali"],
                  [[c("IM_PLATFORM_CATALOG_URL")], "tiada", ["URL asas API katalog produk platform anda; membolehkan ejen mencari produk dan menghantar kad katalog. Memerlukan ", c("IM_SETTINGS_KEY"), "; lihat ", a("Katalog produk", "#product-catalog")]],
                  [[c("IM_AGORA_APP_ID"), ", ", c("IM_AGORA_APP_CERTIFICATE")], "tiada", "Panggilan suara untuk setiap organisasi"],
                  [[c("IM_RTC_CONFIG"), ", ", c("IM_PUSH_CONFIG"), ", ", c("IM_MAIL_CONFIG")], "tiada", ["Fail untuk beberapa pembekal suara, pemberitahuan (aplikasi push dan bahagian pilihan ", c("sms"), ", ", c("email"), " dan ", c("whatsapp"), ", nilai permulaan setiap pembekal, yang boleh diganti oleh pengendali dalam ", a("Integrasi", "#console-integrations"), ") dan e-mel; lihat ", a("E-mel, pemberitahuan tolak dan panggilan", "#channels")]],
                  [[c("IM_CONSOLE_LOCK")], "tiada", ["Jenis pembekal yang dipisahkan koma, dikekalkan dalam persekitaran dan hanya boleh dibaca dalam konsol: ", c("push"), ", ", c("sms"), " (dengan laluannya), ", c("sms_routes"), ", ", c("email"), ", ", c("whatsapp")]],
                  [[c("IM_ARCHIVE_HOT_DAYS")], "90", "Hari sebelum perbualan yang ditutup dipindahkan ke arkib, masa jalan"],
                  [[c("IM_ARCHIVE_RETENTION_MONTHS")], "24", "Bulan sebelum perbualan yang ditutup dipadam; 0 menyimpannya, masa jalan"],
                  [[c("IM_ARCHIVE_CLIENT_IP_DAYS")], "90", "Hari sebelum alamat IP pelawat dikosongkan; 0 menyimpannya, masa jalan"],
                  [[c("IM_NOTIFY_RECORD_DAYS")], "30", "Hari sebelum rekod pemberitahuan backend anda dipadam; 0 menyimpannya, masa jalan"],
                  [[c("IM_NOTIFY_IM_RECORD_DAYS")], "7", "Hari sebelum rekod pemberitahuan tolak bagi mesej dan panggilan sokongan dipadam; 0 menyimpannya, masa jalan"],
                  [[c("IM_NOTIFY_AUDIT_DAYS")], "180", "Hari sebelum peristiwa audit pemberitahuan dipadam; 0 menyimpannya, masa jalan"],
                  [[c("IM_NOTIFY_INBOX_DAYS")], "90", "Hari sebelum item peti masuk dalam aplikasi dipadam; 0 menyimpannya, masa jalan"],
                  [[c("IM_NOTIFY_USAGE_DAYS")], "400", "Hari sebelum kiraan penggunaan harian pemberitahuan dipadam; 0 menyimpannya, masa jalan"],
                  [[c("IM_NOTIFY_ADDRESS_HOURLY")], "10", "Mesej SMS, e-mel atau WhatsApp yang boleh diterima satu alamat sejam bagi setiap saluran (1–1000), masa jalan"],
                  [[c("IM_VISITOR_IP")], [c("on")], [c("off"), " berhenti merekod alamat IP pelawat, masa jalan"]],
                  [[c("IM_GEOIP_DIR"), ", ", c("IM_GEOIP_SOURCES"), ", ", c("IM_GEOIP_DB")], "tiada", "Lokasi anggaran pelawat, masa jalan"],
                  [[c("IM_QUEUE_ABANDON_MINUTES"), ", ", c("IM_QUEUE_MESSAGE_MINUTES"), ", ", c("IM_QUEUE_BOT")], "10, 15, on", "Nilai lalai giliran, masa jalan"],
                  [[c("IM_QUEUE_WELCOME_ZH_CN"), ", ", c("IM_QUEUE_WELCOME_EN_US"), ", ", c("IM_QUEUE_WELCOME_MS_MY"), ", ", c("IM_QUEUE_OFFLINE_*")], "kosong", "Balasan automatik sistem mengikut bahasa; kosong menggunakan teks terbina dalam, masa jalan"],
                  [[c("IM_REALTIME_*")], "lihat konsol", "Had WebSocket bagi setiap pengguna dan alamat, masa jalan"],
                  [[c("IM_METRICS_ADDR")], "mati", "Pendengar Prometheus pada alamat peribadi"],
                  [[c("IM_API_DOCS")], [c("on")], [c("/docs"), " dan ", c("/openapi.json")]],
                ] },
              ],
            },
          ],
        },
        {
          id: "assertion-reference",
          title: "Rujukan penegasan",
          intro: [
            { type: "p", text: ["Setiap penegasan ialah JWT yang ditandatangani dengan RS256, ES256 atau EdDSA, dengan pengepala ", c("kid"), " yang menamakan kunci. Tuntutan umum: ", c("aud"), " ", c("7link-im"), ", ", c("iat"), ", ", c("exp"), " paling lewat 5 minit kemudian, ", c("jti"), " unik sepanjang 8 hingga 128 aksara (diterima sekali sahaja), dan ", c("act"), "."] },
          ],
          sections: [
            {
              id: "assertion-tenant",
              title: "Organisasi",
              blocks: [
                { type: "p", text: [c("tenant"), " menamakan organisasi dan induknya hingga ke akar: ", c("{id, name, type, parent}"), ". ID ialah sehingga 63 huruf kecil, digit dan tanda sempang; ", c("type"), " ialah label anda sendiri seperti merchant, agency atau platform."] },
              ],
            },
            {
              id: "assertion-acts",
              title: "Tuntutan mengikut act",
              blocks: [
                { type: "table", head: ["act", "Tuntutan", "Kesan"], rows: [
                  [[c("requester")], [c("sub"), " (ID pengguna anda), ", c("kind"), " (customer, resident...), ", c("name"), ", ", c("org"), " (kedai yang diwakili oleh ahli peniaga), ", c("queue"), " (nama), ", c("attributes"), " (sehingga 12 fakta yang disahkan)"], "Sesi peminta, 1 jam"],
                  [[c("staff")], [c("sub"), ", ", c("name"), ", ", c("role"), " (agent atau admin), ", c("position"), " (label), ", c("queues"), " (nama)"], "Sesi staf, 8 jam; akaun, giliran dan keahlian menyusul"],
                  [[c("revoke")], [c("target"), " (requester atau staff), ", c("sub"), ", ", c("org")], "Menamatkan sesi dan sambungan"],
                  [[c("tenant")], [c("disabled"), " (true atau false)"], "Menutup atau membuka semula organisasi dan segala-galanya di bawahnya"],
                  [[c("notify")], [c("notification"), " ", c("{client_ref, app, category, priority, collapse_key, ttl_seconds, channels, fallback, targets | topic | audience, content, template, locale, send_at}")], ["Menghantar kepada sehingga 100 orang, satu topik atau semua orang; lihat ", a("Pemberitahuan dari backend anda", "#notifications")]],
                  [[c("notify.read")], [c("query"), " ", c("{id}"), " atau ", c("{client_ref}")], "Status penghantaran"],
                  [[c("notify.category")], [c("category"), " ", c("{key, kind, names, descriptions, default_enabled, locked, position, app, disabled, shared}")], "Mencipta, mengubah atau menyahdayakan kategori"],
                  [[c("notify.preference")], [c("preference"), " ", c("{target, app, category, channel, enabled}")], "Mengubah pilihan seseorang"],
                  [[c("notify.contact")], [c("contacts"), " ", c("[{target, phone, email, locale}]"), " (sehingga 100)"], ["Menetapkan atau mengosongkan telefon, e-mel dan bahasa orang; lihat ", a("Kenalan dan alamat langsung", "#notify-contacts")]],
                  [[c("notify.template")], [c("template"), " ", c("{key, channel, locale, subject, body, html, variables, provider_refs, disabled, shared}")], ["Mencipta, menggantikan atau menyahdayakan templat; lihat ", a("Templat", "#notify-templates")]],
                  [[c("notify.suppression")], [c("suppression"), " ", c("{channel, address, reason, remove}")], ["Menyekat atau menyahsekat alamat; lihat ", a("Sekatan dan berhenti langgan", "#notify-suppressions")]],
                  [[c("notify.topic")], [c("topic"), " ", c("{app, topic, add, remove}"), " (sehingga 100 setiap satu)"], ["Menambah atau membuang orang dalam topik; lihat ", a("Topik", "#notify-topics")]],
                  [[c("notify.cancel")], [c("query"), " ", c("{id}"), " atau ", c("{client_ref}")], ["Membatalkan pemberitahuan; lihat ", a("Penghantaran berjadual dan pembatalan", "#notify-schedule")]],
                  [[c("notify.policy")], [c("policy"), " ", c("{quiet_start, quiet_end, time_zone, marketing_daily, sms_daily, sends_per_minute, shared}")], ["Menetapkan polisi penghantaran; lihat ", a("Polisi penghantaran", "#notify-policies")]],
                ] },
                { type: "p", text: "Staf yang dinyahdayakan oleh pentadbir IM kekal dinyahdayakan apabila platform anda melog masuk mereka semula; staf yang dibatalkan oleh platform anda didayakan semula oleh penegasan staf seterusnya." },
              ],
            },
            {
              id: "spring-errors",
              title: "Ralat dan cubaan semula",
              blocks: [
                { type: "table", head: ["Status", "Maksud", "Tindakan"], rows: [
                  ["400", "Tuntutan tidak sah: ID, label atau nama di luar julat, terlalu banyak giliran, atau rantaian induk yang berpusing", "Betulkan tuntutan; jangan cuba semula"],
                  ["401", "Tandatangan salah, kunci tidak dikenali, audiens salah, tamat tempoh, atau jti yang sudah digunakan", "Semak jam dan ID kunci; tandatangani penegasan baharu"],
                  ["403", "Organisasi atau salah satu induknya dinyahdayakan, atau pentadbir IM telah menyahdayakan staf ini", "Jangan cuba semula sehingga dipulihkan"],
                  ["503", "IM tidak dapat memuatkan JWKS anda dan tiada kunci dalam cache", "Cuba semula dengan tangguhan; pastikan alamat JWKS boleh dicapai"],
                ] },
                { type: "p", text: "Membuka sesi semula untuk orang yang sama adalah selamat: identiti dan sejarahnya kekal sama." },
              ],
            },
            {
              id: "spring-rotation",
              title: "Putaran kunci",
              blocks: [
                { type: "steps", items: [
                  ["Jana kunci baharu dengan ", c("kid"), " baharu dan siarkan kedua-dua kunci dalam dokumen JWKS."],
                  ["Tukar tandatangan kepada kunci baharu. IM mengambil JWKS semula apabila menemui ", c("kid"), " yang tidak dikenali."],
                  "Selepas 5 minit tiada penegasan bertandatangan kunci lama yang sah; buang kunci itu daripada dokumen JWKS.",
                ] },
                { type: "p", text: "IM terus menggunakan kunci dalam cache paling lama sejam semasa alamat JWKS anda tidak dapat dicapai." },
              ],
            },
          ],
        },
      ],
    },
  ],
};

export default content;
