import * as s from "./samples";
import { a, b, c, type HelpContent } from "./types";

const content: HelpContent = {
  locale: "ms-MY",
  ui: {
    title: "Pusat bantuan",
    tagline: "Cara pelawat, pelanggan, peniaga, ejen, pentadbir dan pengendali menggunakan 7link Khidmat pelanggan, serta cara mengintegrasikannya daripada backend Spring Boot.",
    brand: "7link Khidmat pelanggan",
    language: "Bahasa",
    contents: "Kandungan",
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
  },
  chapters: [
    {
      id: "overview",
      title: "Gambaran keseluruhan dan peranan",
      intro: [
        { type: "p", text: "7link Khidmat pelanggan (Mercury) ialah perkhidmatan sokongan pelanggan berbilang penyewa untuk pasaran dalam talian dan aplikasi SaaS. Ia menyediakan sembang langsung dengan giliran ejen, tiket dengan penjejakan SLA, pangkalan pengetahuan, perbualan e-mel, pemberitahuan mudah alih dan panggilan suara pilihan. Perkhidmatan Go berjalan sebagai beberapa replika yang disokong oleh MySQL dan Redis." },
      ],
      sections: [
        {
          id: "roles",
          title: "Peranan",
          blocks: [
            { type: "table", head: ["Peranan", "Siapa", "Tempat mereka bekerja"], rows: [
              ["Pelawat (tetamu)", "Seseorang yang belum log masuk dan memasuki penyewa sebagai tetamu", ["Aplikasi sokongan (", c("/"), ")"]],
              ["Pelanggan yang log masuk", "Pengguna platform anda, yang log masuk ke platform anda, dihantar ke sokongan dengan sesi peminta", "Aplikasi sokongan, Web SDK terbenam, atau SDK Android dan iOS"],
              ["Ahli peniaga", "Ahli sesebuah kedai yang menghubungi platform bagi pihak kedai tersebut", "Aplikasi sokongan dengan sesi peminta peniaga, atau \"Hubungi sokongan platform\" dalam meja kerja peniaga"],
              ["Ejen", "Kakitangan penyewa yang menjawab perbualan", "Meja kerja ejen dalam aplikasi sokongan"],
              ["Pentadbir penyewa", "Pentadbir sesebuah penyewa", "Meja kerja (staf, giliran, syif, kapasiti) dan Konsol operasi untuk penyewa mereka sendiri"],
              ["Pengendali platform", ["Pentadbir organisasi teratas yang dicipta platform anda (atau penyewa yang dinamakan oleh ", c("IM_OPERATOR_TENANT"), ")"], "Konsol operasi untuk setiap penyewa, gambaran keseluruhan platform dan tetapan masa jalan"],
            ] },
          ],
        },
        {
          id: "tenants",
          title: "Penyewa",
          blocks: [
            { type: "p", text: "Setiap perbualan, ejen, giliran dan tetapan dimiliki oleh penyewa, yang dikenal pasti dengan slug pendek seperti demo atau shop-7. Platform B2B2C biasanya menjalankan dua jenis penyewa:" },
            { type: "list", items: [
              [b("Penyewa platform"), " — dikendalikan oleh pasukan platform itu sendiri. Pelanggan dan peniaga bertanya kepada platform di sini."],
              [b("Penyewa sokongan kedai (Peniaga)"), " — satu bagi setiap peniaga. Pelanggan yang bertanya kepada kedai bercakap dengan ejen kedai itu sendiri di sini."],
            ] },
            { type: "note", tone: "note", text: "Organisasi membentuk pokok sebarang kedalaman: platform, peniaga, ejensi, pejabat pengurusan hartanah atau apa-apa jenis yang anda namakan. Ia dicipta kali pertama penegasan bertandatangan platform anda menyebutnya, dan Ejen mana-mana organisasi yang mempunyai induk boleh menghubunginya dari meja kerja." },
          ],
        },
      ],
    },
    {
      id: "visitor",
      title: "Aliran kerja pelawat (tetamu)",
      sections: [
        {
          id: "visitor-start",
          title: "Mulakan perbualan",
          blocks: [
            { type: "steps", items: [
              ["Buka aplikasi sokongan. Pautan dengan ", c("?tenant=<slug>"), " mengisi penyewa terlebih dahulu; jika tidak, masukkan ID Penyewa."],
              "Pilih \"Teruskan sebagai pelawat\".",
              "Masukkan subjek dan pilih \"Perbualan baharu\". Perbualan menunggu dalam giliran sehingga ejen mengambilnya.",
            ] },
            { type: "p", text: ["Pautan juga boleh menerangkan item yang dibincangkan dengan ", c("item_type"), ", ", c("item_id"), ", ", c("item_title"), ", ", c("item_url"), " dan ", c("item_price"), ". Ejen melihatnya dalam panel pelawat."] },
            { type: "code", sample: s.itemLink },
            { type: "note", tone: "note", text: ["Kemasukan tetamu hanya tersedia untuk penyewa yang menerima permintaan tanpa nama. Penyewa yang dikonfigurasikan dengan ", c("require_routed_requesters"), " tidak mengeluarkan sesi tetamu."] },
          ],
        },
        {
          id: "visitor-waiting",
          title: "Semasa menunggu",
          blocks: [
            { type: "p", text: "Sepanduk di atas mesej menunjukkan kedudukan pelawat:" },
            { type: "list", items: [
              "kedudukan dalam giliran dan bilangan orang yang menunggu;",
              "anggaran masa menunggu, dilabel \"kira-kira\", atau \"lebih daripada 2 jam\" untuk penantian yang panjang;",
              "\"Tiada ejen tersedia sekarang\" apabila tiada sesiapa yang menerima sembang; kedudukan dan bilangan masih dipaparkan.",
            ] },
            { type: "p", text: ["Bot menghantar ucapan alu-aluan dengan kedudukan dan anggaran masa menunggu. Mesej bot membawa label ", b("Bot"), " dan bermula dengan ", c("[Auto-reply]"), " (", c("【自动回复】"), " dalam bahasa Cina, ", c("[Balasan automatik]"), " dalam bahasa Melayu)."] },
            { type: "p", text: "Apabila pelawat menulis semasa menunggu, bot mungkin mencadangkan sehingga 3 artikel pangkalan pengetahuan yang diterbitkan yang sepadan dengan mesej tersebut. Pelawat boleh membuka artikel yang dicadangkan daripada perbualan. Apabila tiada yang sepadan, bot berdiam diri." },
          ],
        },
        {
          id: "visitor-leave-message",
          title: "Tinggalkan mesej",
          blocks: [
            { type: "p", text: "Daripada menunggu, pelawat boleh meninggalkan mesej pada bila-bila masa melalui pautan \"Tinggalkan mesej sahaja\". Selepas penantian yang panjang (15 minit secara lalai), bot juga menawarkannya sekali." },
            { type: "list", items: [
              "E-mel atau nombor telefon diperlukan (sekurang-kurangnya satu). Nama dan nota adalah pilihan.",
              "Perbualan kekal dalam giliran dan ejen mengambilnya seperti biasa; ia tidak sekali-kali ditutup sebagai ditinggalkan.",
              "Ejen melihat lencana Mesej dan butiran hubungan dalam panel pelawat.",
            ] },
          ],
        },
        {
          id: "visitor-end",
          title: "Ejen menyertai dan penutupan",
          blocks: [
            { type: "list", items: [
              "Apabila ejen mengambil perbualan, bot menghantar \"Seorang ejen telah menyertai\" dan sepanduk hilang.",
              "Pelawat atau ejen boleh menutup perbualan.",
              "Jika pelawat berada di luar talian semasa masih menunggu, perbualan ditutup sebagai ditinggalkan selepas 10 minit secara lalai, dan bot menghantar nota penutupan. Peminta yang mempunyai peranti tolak mudah alih berdaftar dikecualikan.",
            ] },
          ],
        },
      ],
    },
    {
      id: "b2b2c",
      title: "Aliran kerja pelanggan dan peniaga yang log masuk (B2B2C)",
      intro: [
        { type: "p", text: "Pengguna yang log masuk tidak pernah melihat kata laluan sokongan. Backend platform anda menjamin mereka dengan sesi peminta." },
        { type: "flow", label: "Aliran sesi peminta", steps: [
          { title: "Pengguna platform", detail: "Log masuk ke platform anda" },
          { title: "Backend Spring Boot", detail: "Mengesahkan identiti dan membenarkan destinasi" },
          { title: "POST platform/sessions", detail: "Dengan penegasan bertandatangan" },
          { title: "Token", detail: "Sah selama satu jam" },
          { title: "Klien", detail: "#requester=<token> atau SDK" },
          { title: "Perbualan", detail: "Dalam penyewa kedai atau penyewa platform" },
        ] },
      ],
      sections: [
        {
          id: "b2b2c-destinations",
          title: "Siapa bercakap dengan siapa",
          blocks: [
            { type: "table", head: ["Peminta", "Destinasi", "Badan sesi"], rows: [
              ["Pelanggan yang bertanya kepada kedai", "Penyewa sokongan kedai", ["kind ", c("customer"), ", subject = ID akaun pelanggan"]],
              ["Pelanggan yang bertanya kepada platform", "Penyewa platform", ["kind ", c("customer"), ", secara pilihan ", c("queue_id"), " Pelanggan"]],
              ["Ahli peniaga yang bertanya kepada platform", "Penyewa platform", ["kind ", c("merchant"), ", subject = ID ahli, ", c("shop"), " = kedai, selepas menyemak bahawa ahli itu boleh mewakili kedai"]],
              ["Ejen peniaga yang bertanya kepada platform", "Penyewa platform yang dipautkan", "\"Hubungi sokongan platform\" dalam meja kerja (tiada panggilan backend)"],
            ] },
            { type: "p", text: "Identiti — dan oleh itu sejarah perbualan — kekal sama untuk penyewa, kind, subject dan shop yang sama." },
          ],
        },
        {
          id: "b2b2c-queues",
          title: "Pengikatan giliran",
          blocks: [
            { type: "list", items: [
              ["Hantar ", c("queue_id"), " apabila backend anda memilih giliran bernama. Mercury menyemak bahawa giliran itu milik penyewa, dan sesi kemudian menggunakannya untuk perbualan baharu walaupun klien tidak menyatakannya."],
              "Mencipta perbualan dalam giliran lain dengan sesi tersebut mengembalikan HTTP 403.",
              ["Dengan ", c("\"require_routed_requesters\": true"), " dalam entri penyewa, ", c("queue_id"), " diperlukan, dan sesi tetamu dinyahdayakan untuk penyewa tersebut."],
              "Berikan giliran bernama yang berasingan untuk pertanyaan pelanggan dan peniaga platform apabila staf yang berbeza mengendalikannya.",
            ] },
          ],
        },
        {
          id: "b2b2c-context",
          title: "Atribut yang disahkan dan konteks item",
          blocks: [
            { type: "list", items: [
              [c("display_name"), " (sehingga 160 aksara) memberitahu ejen siapa peminta. Sesi kemudian tanpanya mengekalkan nama yang disimpan."],
              [c("attributes"), ": sehingga 12 fakta yang disahkan seperti tahap keahlian; setiap label sehingga 32 dan setiap nilai sehingga 200 aksara. Ejen melihatnya sebagai butiran yang disahkan. Menghantar atribut menggantikan set yang disimpan; tidak menghantarnya mengekalkan set tersebut."],
              ["Item yang dibincangkan datang daripada pautan sokongan: ", c("?item_type=&item_id=&item_title=&item_url=&item_price="), ". Ia dilaporkan oleh klien, jadi ejen melihatnya sebagai tidak disahkan."],
            ] },
          ],
        },
        {
          id: "b2b2c-revoke",
          title: "Log keluar dan pembatalan",
          blocks: [
            { type: "p", text: ["Apabila pengguna log keluar, digantung, atau ahli kehilangan akses kepada kedai, panggil ", c("POST /v1/tenants/{slug}/requester-sessions/revoke"), " dengan kind, subject dan shop yang sama. Ia membatalkan setiap token yang masih aktif untuk identiti tersebut dan memutuskan sambungan masa nyatanya pada semua replika. Panggilan ini idempoten."] },
            { type: "p", text: "Sebelum jam tamat, klien meminta sesi baharu daripada backend anda." },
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
              "Buka aplikasi sokongan dan log masuk dengan \"Log masuk staf\" (Penyewa, nama pengguna dan kata laluan).",
              "Pilih \"Mula terima sembang\". Meja kerja menyegarkan ketersediaan anda setiap 15 saat; jika ia berhenti (contohnya tab ditutup), ketersediaan anda luput selepas 45 saat.",
              "Pilih \"Jeda sembang baharu\" untuk berhenti menerima perbualan baharu sementara anda menyelesaikan perbualan semasa.",
            ] },
            { type: "p", text: "Tugasan automatik memberikan ejen yang tersedia dan masih mempunyai kapasiti perbualan layak yang paling lama dalam giliran yang dianggotainya. Anda juga boleh memilih perbualan yang menunggu dan menekan \"Ambil perbualan\". Pengambilan manual dan serahan juga mematuhi kapasiti." },
          ],
        },
        {
          id: "workbench-conversation",
          title: "Mengendalikan perbualan",
          blocks: [
            { type: "list", items: [
              "Pindah: serahkan perbualan kepada ejen lain. Dalam giliran bernama, hanya ahli giliran tersebut boleh menerimanya.",
              "Panel pelawat: alamat IP dan lokasi anggaran, peranti dan saluran, bahasa dan zon waktu, halaman dan item yang dibincangkan, status log masuk, atribut yang disahkan, status dalam talian dan kali terakhir dilihat, serta butiran hubungan bagi mesej yang ditinggalkan.",
              "Lampiran sehingga 10 MiB dan nota suara sehingga 60 saat. Imej dan fail PDF boleh dipratonton; audio dan video dimainkan di tempat.",
              "Pangkalan pengetahuan: cari artikel yang diterbitkan dan masukkan satu ke dalam balasan anda.",
              "Tiket: tukar perbualan menjadi tiket dengan tugasan, keutamaan, nota dalaman dan sejarah penyelesaian; tiket yang telah diselesaikan boleh dibuka semula.",
              "Tutup perbualan apabila selesai.",
            ] },
          ],
        },
        {
          id: "workbench-more",
          title: "Laporan dan sokongan platform",
          blocks: [
            { type: "list", items: [
              "Laporan: laporan operasi merangkumi julat tarikh bagi setiap giliran, dengan angka perjawatan dan sokongan.",
              "SLA: dasar giliran menetapkan sasaran respons pertama dan penyelesaian, waktu perniagaan dan eskalasi automatik.",
              "Ejen peniaga: apabila penyewa peniaga dipautkan kepada penyewa platform, \"Hubungi sokongan platform\" membuka sesi platform selama satu jam dalam tetingkap baharu sebagai peminta peniaga untuk kedai yang dipautkan. Benarkan tetingkap timbul untuk laman sokongan.",
            ] },
          ],
        },
      ],
    },
    {
      id: "queue-experience",
      title: "Pengalaman giliran",
      sections: [
        {
          id: "queue-states",
          title: "Keadaan perbualan",
          blocks: [
            { type: "table", head: ["Keadaan", "Maksud"], rows: [
              ["waiting", "Belum ditugaskan, belum ditutup, tiada mesej ditinggalkan"],
              ["message", "Belum ditugaskan, belum ditutup, peminta telah meninggalkan mesej"],
              ["assigned", "Seorang ejen sedang mengendalikannya"],
              ["closed", ["Ditutup, dengan sebab ", c("closed"), " atau ", c("abandoned")]],
            ] },
            { type: "p", text: "Meninggalkan mesej hanya dibenarkan semasa menunggu; pada perbualan yang telah ditugaskan atau ditutup, atau untuk kali kedua, ia mengembalikan 409 \"Perbualan tidak dalam keadaan menunggu\"." },
          ],
        },
        {
          id: "queue-calculations",
          title: "Cara angka dikira",
          blocks: [
            { type: "list", items: [
              [b("Kedudukan"), ": 1 + Perbualan waiting dan message yang dicipta lebih awal dalam penyewa dan giliran yang sama, mengikut susunan penghalaan."],
              [b("Menunggu"), ": perbualan waiting dan message dalam giliran tersebut."],
              [b("Masa pengendalian"), ": purata (ditutup − pertama kali ditugaskan) bagi perbualan giliran itu yang ditutup dalam 24 jam terakhir; jika kurang daripada 3, nilainya 300 saat."],
              [b("Anggaran masa menunggu"), ": ceil(kedudukan ÷ max(1, ejen yang menerima)) × masa pengendalian, dibundarkan ke atas kepada minit penuh. Ejen yang menerima ialah ejen yang diaktifkan, dalam syif, hadir dan ahli giliran tersebut (mana-mana ejen untuk giliran lalai)."],
              "Tanpa ejen yang menerima, tiada anggaran, dan peminta melihat \"Tiada ejen tersedia sekarang\".",
            ] },
            { type: "code", sample: s.queueStatus, caption: "GET /v1/conversations/{id}/queue" },
          ],
        },
        {
          id: "queue-bot",
          title: "Peraturan bot",
          blocks: [
            { type: "list", items: [
              "Bot tidak menggunakan model bahasa luaran. Ia menghantar ucapan alu-aluan, cadangan artikel, nota ejen telah menyertai, tawaran meninggalkan mesej dan nota ditinggalkan.",
              "Paling banyak 10 mesej bot bagi setiap perbualan, dan paling banyak 1 balasan cadangan setiap 30 saat.",
              "Cadangan menyenaraikan sehingga 3 tajuk artikel yang diterbitkan. Mesej yang lebih pendek daripada 2 aksara tidak dicari.",
            ] },
          ],
        },
        {
          id: "queue-settings",
          title: "Tetapan",
          blocks: [
            { type: "table", head: ["Tetapan masa jalan", "Lalai", "Maksud"], rows: [
              [[c("queue.abandon_minutes")], "10", "Tutup perbualan yang menunggu selepas peminta berada di luar talian selama tempoh ini (0–1440)"],
              [[c("queue.message_minutes")], "15", "Tawarkan untuk meninggalkan mesej selepas menunggu selama tempoh ini (0–1440)"],
              [[c("queue.bot")], "true", "Bot dihidupkan atau dimatikan"],
            ] },
            { type: "p", text: ["Pengendali platform menukar nilai lalai dalam tetapan masa jalan konsol. Pentadbir penyewa mengatasinya bagi setiap giliran, termasuk giliran lalai, pada halaman konsol Tetapan giliran, dan boleh menetapkan teks alu-aluan sehingga 500 aksara. Menetapkan masa kepada ", b("0"), " mematikan ciri tersebut. Perubahan berkuat kuasa dalam masa 30 saat."] },
            { type: "code", sample: s.queuePolicy },
            { type: "note", tone: "warning", text: "Penutupan perbualan yang ditinggalkan memerlukan kehadiran masa nyata (Redis). Tanpanya, tugas tersebut tidak berjalan dan konsol tidak menunjukkan angka ditinggalkan." },
          ],
        },
      ],
    },
    {
      id: "administration",
      title: "Pentadbiran",
      sections: [
        {
          id: "admin-bootstrap",
          title: "Pentadbir pertama",
          blocks: [
            { type: "p", text: ["Dengan platform, pentadbir datang daripadanya: penegasan staf dengan role admin. Tanpa platform, buka konsol selepas permulaan pertama: ia menawarkan borang sekali guna untuk organisasi dan pentadbir pertamanya, yang meminta kod persediaan yang dicetak dalam log pelayan. Untuk pemasangan berskrip, tetapkan ", c("IM_BOOTSTRAP_PASSWORD"), " kepada kata laluan awal sekurang-kurangnya 12 bait dan jalankan arahan di bawah."] },
            { type: "code", sample: s.bootstrapAdmin },
          ],
        },
        {
          id: "admin-staff",
          title: "Akaun staf",
          blocks: [
            { type: "steps", items: [
              "Dalam \"Urus staf\", masukkan nama pengguna untuk dijemput dan pilih \"Jana jemputan\".",
              "Berikan kod jemputan sekali guna kepada ejen baharu. Ia sah selama 24 jam.",
              "Ejen memilih \"Terima jemputan\", memasukkan kod dan menetapkan kata laluan, kemudian log masuk.",
            ] },
            { type: "p", text: "\"Nyahaktifkan\" menarik balik akses seseorang staf dan membatalkan sesinya; sambungan masa nyata yang terbuka ditutup pada setiap replika." },
          ],
        },
        {
          id: "admin-queues",
          title: "Giliran, syif dan kapasiti",
          blocks: [
            { type: "list", items: [
              "\"Urus giliran\": cipta giliran bernama dan tambah atau keluarkan ejen. Giliran bernama mengehadkan pengambilan dan serahan kepada ahli; giliran lalai terbuka kepada setiap ejen yang diaktifkan. Selesaikan atau pindahkan perbualan aktif ejen dalam sesuatu giliran sebelum mengeluarkannya.",
              "Setiap giliran boleh mempunyai sasaran SLA (respons pertama dan penyelesaian dalam minit; 0 menyahdayakannya) dan eskalasi automatik bagi perbualan dan tiket yang tertunggak.",
              "Jadual staf: syif mingguan dalam UTC. Hidupkan \"Gunakan syif untuk tugasan automatik\" untuk menghala hanya kepada ejen yang dalam syif.",
              "Kapasiti sembang: bilangan maksimum perbualan aktif bagi setiap ejen. Tugasan automatik, pengambilan dan serahan mematuhinya.",
            ] },
          ],
        },
      ],
    },
    {
      id: "console",
      title: "Konsol operasi",
      intro: [
        { type: "p", text: ["Konsol di ", a("console.html", "./console.html"), " menunjukkan keadaan langsung dan angka bergulir 24 jam. Laporan julat tarikh kekal dalam meja kerja."] },
      ],
      sections: [
        {
          id: "console-access",
          title: "Siapa melihat apa",
          blocks: [
            { type: "table", head: ["Peranan", "Akses"], rows: [
              ["Pentadbir penyewa", "Papan pemuka langsung dan Tetapan giliran bagi penyewa mereka sendiri"],
              [["Pengendali platform (pentadbir organisasi teratas, atau ", c("IM_OPERATOR_TENANT"), ")"], "Mana-mana penyewa atau Semua penyewa, gambaran keseluruhan platform, tetapan masa jalan dan sejarah perubahan"],
              ["Staf lain dan peminta", "Tiada akses"],
            ] },
          ],
        },
        {
          id: "console-live",
          title: "Papan pemuka langsung",
          blocks: [
            { type: "list", items: [
              "Jalur langsung: menunggu (dengan penantian paling lama), aktif, ejen yang menerima, pengguna dalam talian, dan mesej sesaat dengan garis mini 60 minit.",
              "Perbualan bagi setiap giliran, masa menunggu dan pengendalian, 24 jam terakhir (dibuka, ditutup, purata tempoh, respons pertama, pelanggaran, ditinggalkan dan mesej ditinggalkan), ejen dengan beban mereka, dan pengguna dalam talian mengikut peranan.",
              "Halaman ini meninjau setiap 5 saat semasa kelihatan.",
            ] },
            { type: "p", text: "Penggera diterbitkan daripada angka langsung:" },
            { type: "table", head: ["Penggera", "Tahap", "Peraturan"], rows: [
              ["Tiada ejen yang menerima", "Kritikal", "Terdapat perbualan menunggu dan tiada ejen yang menerima"],
              ["Penantian panjang", "Amaran", "Penantian paling lama melebihi 5 minit"],
              ["Pelanggaran respons pertama", "Amaran", "Sebarang pelanggaran dalam 24 jam terakhir"],
              ["Beban tinggi", "Amaran", "Perbualan aktif pada 90% atau lebih daripada kapasiti"],
              ["Pengabaian", "Amaran", "Perbualan ditinggalkan pada 20% atau lebih daripada perbualan yang ditutup dalam 24 jam"],
              ["Masa nyata", "Amaran", "Masa nyata tidak tersedia atau tinjauan separa"],
            ] },
            { type: "p", text: "Trend memetakan menunggu, aktif, pengguna dalam talian, ejen dan mesej sepanjang 1 jam, 6 jam atau 24 jam. Jurang bermaksud minit itu tidak disampel (contohnya semasa tiada replika berjalan), bukan sifar." },
          ],
        },
        {
          id: "console-overview",
          title: "Gambaran keseluruhan platform",
          blocks: [
            { type: "p", text: "Pengendali melihat jumlah merentas penyewa, sehingga 100 Penyewa yang boleh ditapis mengikut slug, replika dengan sambungannya, prob kebergantungan, outbox dan suapan GeoIP. Penggeranya:" },
            { type: "table", head: ["Penggera", "Tahap", "Peraturan"], rows: [
              ["Kebergantungan tidak berfungsi", "Kritikal", "Prob kebergantungan gagal"],
              ["Penyewa tanpa pengawasan", "Amaran", "Penyewa dengan pelawat menunggu dan tiada ejen bersambung"],
              ["Masa nyata", "Amaran", "Tinjauan merentas replika gagal"],
              ["Outbox", "Amaran", "Penghantaran masa nyata paling lama melebihi 60 saat"],
              ["GeoIP", "Maklumat", "Suapan GeoIP tidak dimuatkan"],
            ] },
          ],
        },
        {
          id: "console-settings",
          title: "Tetapan masa jalan dan sejarah perubahan",
          blocks: [
            { type: "list", items: [
              "Pengendali menukar had masa nyata, tangkapan IP Pelawat, muat turun GeoIP, label metrik bagi setiap penyewa dan nilai lalai giliran tanpa mula semula. Setiap replika menggunakan perubahan dalam masa 5 saat.",
              "Simpan dan Set semula memerlukan sebab (1–200 aksara). Setiap baris menunjukkan sumbernya: konsol, persekitaran atau lalai.",
              "Simpanan berdasarkan semakan lama ditolak dengan 409 dan baris dimuat semula, jadi dua pengendali tidak boleh menulis ganti perubahan satu sama lain.",
              ["Tetapan rahsia hanya boleh ditulis dan memerlukan ", c("IM_SETTINGS_KEY"), " (32 bait, base64)."],
              "Sejarah perubahan menyenaraikan setiap perubahan dengan nilai lama dan baharu (rahsia disembunyikan), sebab, pengendali dan masa.",
            ] },
          ],
        },
        {
          id: "console-storage",
          title: "Storan mesej dan tempoh simpanan",
          blocks: [
            { type: "p", text: "Mesej perbualan terkini disimpan dalam pangkalan data. Perbualan yang telah lama ditutup dipindahkan secara automatik ke storan objek (baldi lampiran), satu fail termampat bagi setiap perbualan, jadi saiz pangkalan data kekal stabil walau berapa lama platform berjalan. Ejen dan peminta tidak perasan apa-apa: sejarah, hasil carian dan muat turun lampiran membaca arkib secara telus." },
            { type: "table", head: ["Tetapan masa jalan", "Lalai", "Maksud"], rows: [
              [[c("archive.hot_days")], "90", "Pindahkan perbualan ke arkib selepas sekian hari ia ditutup (7–3650)"],
              [[c("archive.retention_months")], "0", "Padam perbualan, mesej, lampiran dan arkibnya selepas sekian bulan ia ditutup; 0 menyimpan semuanya (0–600)"],
            ] },
            { type: "list", items: [
              "Pengarkiban berjalan setiap minit pada satu replika, bermula dengan yang paling lama. Salinan ditulis, dibaca semula dan disemak sebelum sebarang baris dipadam.",
              "Perbualan diarkibkan hanya selepas tolakannya tamat tempoh dan panggilannya berakhir. Perbualan dengan tiket yang belum diselesaikan tidak akan dipadam.",
              "Carian merangkumi subjek semua perbualan dan teks mesej dalam tempoh panas. Carian yang mengambil masa lebih 3 saat memulangkan padanan subjek dan memaklumkannya.",
              ["Pengarkiban memerlukan storan objek (", c("IM_S3_ENDPOINT"), "). Tanpanya, semua mesej kekal dalam pangkalan data."],
            ] },
            { type: "note", tone: "warning", text: "Pemadaman selepas tempoh simpanan tidak boleh dibuat asal. Persetujui tempoh dengan keperluan perlindungan data setiap penyewa sebelum menetapkannya." },
          ],
        },
      ],
    },
    {
      id: "spring-boot",
      title: "Panduan integrasi Spring Boot",
      intro: [
        { type: "p", text: ["Panduan ini menyambungkan backend Spring Boot 3 (Java 17+) kepada Mercury. Backend anda menandatangani penegasan ringkas untuk setiap panggilan dengan kunci peribadinya; Mercury menyemaknya dengan kunci awam anda. Tiada apa yang didaftarkan bagi setiap kedai, baris gilir atau staf: semuanya dicipta kali pertama penegasan menyebutnya. Kontrak penuh ada dalam ", a("rujukan API", "/docs"), "."] },
      ],
      sections: [
        {
          id: "spring-prerequisites",
          title: "Keperluan",
          blocks: [
            { type: "list", items: [
              "Sepasang kunci RSA (2048 bit atau lebih) dalam pengurus rahsia anda. Hanya backend anda memegang kunci peribadi.",
              ["URL awam pada backend anda yang menyiarkan kunci awam sebagai dokumen JWKS, dan ", c("IM_PLATFORM_JWKS_URL"), " ditetapkan kepadanya pada setiap replika Mercury. Itu sahaja tetapan di sisi pelayan."],
              "ID organisasi anda: ID snowflake sebagai teks boleh digunakan terus. Kedai, ejensi, pejabat pengurusan hartanah dan baris gilir tidak perlu didaftarkan.",
            ] },
            { type: "code", sample: s.platformEnv, caption: "Mercury" },
          ],
        },
        {
          id: "spring-config",
          title: "Konfigurasi dan kunci",
          blocks: [
            { type: "p", text: ["Kebergantungan di bawah membawa Nimbus JOSE + JWT, pustaka yang sudah digunakan Spring Security untuk OAuth2. ", c("SupportKeys"), " memuatkan kunci peribadi dan menyiarkan separuh awamnya."] },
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
            { type: "p", text: ["Setiap panggilan menandatangani penegasan baharu: ", c("aud"), " ", c("7link-im"), ", jangka hayat paling lama 5 minit dan ", c("jti"), " unik yang diterima sekali sahaja. ", c("tenant"), " menamakan organisasi bersama induknya hingga sebarang kedalaman; ", c("type"), " ialah label anda sendiri."] },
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
              ["Bagi staf kedai, hantar penegasan staf dengan nama, ", c("role"), " (", c("agent"), " atau ", c("admin"), "), ", c("position"), " dan ", c("queues"), ". Akaun, baris gilir dan keahlian menyusul."],
              "Kembalikan token, masa tamat dan URL sokongan sahaja.",
            ] },
            { type: "code", sample: s.supportController },
          ],
        },
        {
          id: "spring-logout",
          title: "Batalkan semasa log keluar",
          blocks: [
            { type: "code", sample: s.logoutHandler },
            { type: "note", tone: "note", text: ["Penegasan ", c("revoke"), " mengambil ", c("target"), " (", c("requester"), " atau ", c("staff"), "), ", c("sub"), " dan, bagi ahli yang mewakili kedai, ", c("org"), ". Ia menamatkan sesi dan sambungan pada setiap replika. Staf yang dibatalkan kekal dinyahdayakan hingga penegasan ", c("staff"), " seterusnya. Untuk menutup kedai, hantar ", c("tenant"), " dengan ", c("disabled"), " true; semua di bawahnya turut berhenti, dan data disimpan."] },
          ],
        },
        {
          id: "spring-errors",
          title: "Ralat dan cubaan semula",
          blocks: [
            { type: "table", head: ["Status", "Maksud", "Tindakan"], rows: [
              ["400", "Tuntutan tidak sah: ID, label atau nama di luar julat, terlalu banyak baris gilir, atau rantaian induk yang berpusing", "Betulkan tuntutan; jangan cuba semula"],
              ["401", "Tandatangan salah, kunci tidak dikenali, audiens salah, tamat tempoh, atau jti yang sudah digunakan", "Semak jam dan ID kunci; tandatangani penegasan baharu"],
              ["403", "Organisasi atau salah satu induknya dinyahdayakan", "Jangan cuba semula sehingga dipulihkan"],
              ["503", "Mercury tidak dapat memuatkan JWKS anda dan tiada kunci dalam cache", "Cuba semula dengan tangguhan; pastikan URL JWKS boleh dicapai"],
              ["5xx", "Perkhidmatan tidak tersedia", "Cuba semula hingga 3 kali dengan penegasan baharu setiap kali"],
            ] },
            { type: "p", text: "Membuka sesi semula untuk orang yang sama adalah selamat: identiti dan sejarahnya kekal sama." },
          ],
        },
        {
          id: "spring-rotation",
          title: "Putaran kunci",
          blocks: [
            { type: "p", text: "Putaran tidak memerlukan mula semula di mana-mana pihak." },
            { type: "steps", items: [
              ["Jana kunci baharu dengan ", c("kid"), " baharu dan siarkan kedua-dua kunci dalam dokumen JWKS."],
              ["Tukar tandatangan kepada kunci baharu. Mercury mengambil JWKS semula apabila menemui ", c("kid"), " yang tidak dikenali."],
              "Selepas 5 minit tiada penegasan bertandatangan kunci lama yang sah; buang kunci itu daripada dokumen JWKS.",
            ] },
          ],
        },
        {
          id: "spring-client-side",
          title: "Buka sokongan dari klien",
          blocks: [
            { type: "p", text: ["Klien paling mudah membuka aplikasi sokongan dengan token dalam fragmen. Fragmen tidak dihantar ke pelayan, dan aplikasi membuangnya dari bar alamat. Staf membuka meja kerja dengan ", c("#staff="), ", dan pentadbir membuka konsol dengan ", c("/console.html#staff="), "."] },
            { type: "code", sample: s.frontendOpen },
            { type: "p", text: ["Atau benamkan Web SDK dan kendalikan perbualan sendiri. Sediakan ", c("/v1"), " dan ", c("/connection"), " dari asal sokongan melalui get laluan anda."] },
            { type: "code", sample: s.sdkOpen },
            { type: "p", text: "Klien Android dan iOS menghantar sesi kepada kaedah pengesahan SDK atau mengesahkan token dengan resumeRequester." },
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
        {
          id: "spring-legacy",
          title: "Rahsia penyewa terdahulu",
          blocks: [
            { type: "p", text: ["Penggunaan yang memakai ", c("IM_REQUESTER_CONFIG"), " dan ", c("POST /v1/tenants/{slug}/requester-sessions"), " terus berfungsi tanpa perubahan; kedua-dua laluan boleh melayani penyewa yang sama. Integrasi baharu patut menggunakan penegasan: tiada rahsia, fail atau mula semula bagi setiap kedai."] },
          ],
        },
      ],
    },
    {
      id: "clients",
      title: "Aplikasi klien",
      intro: [
        { type: "p", text: "Setiap klien menggunakan alamat perkhidmatan dan token yang sama. Backend anda menukar token peminta (lihat panduan Spring Boot); tetamu tanpa nama membuka sesi dengan slug penyewa. Klien hanya melukis antara muka: mesej, giliran, bot, isyarat panggilan dan peraturan lampiran semuanya berjalan pada pelayan." },
      ],
      sections: [
        {
          id: "clients-matrix",
          title: "Ringkasan klien",
          blocks: [
            { type: "table", head: ["Klien", "Digunakan oleh", "Cara integrasi", "Masa nyata", "Makluman ketika tiada"], rows: [
              ["Meja kerja Web", "Ejen, pentadbir", ["Buka alamat perkhidmatan dalam pelayar dan log masuk"], "WebSocket (JSON)", "—"],
              ["Halaman peminta Web / H5", "Pelanggan, peniaga", ["Buka ", c("support_url#requester=token"), "; tiada pembangunan"], "WebSocket (JSON)", "—"],
              ["Antara muka Web / H5 sendiri", "Pelanggan, peniaga", [c("@sevenlink/support-sdk"), " (TypeScript)"], "WebSocket (JSON)", "—"],
              ["Android", "Pelanggan, peniaga, ejen", ["SDK Kotlin (AAR)"], "WebSocket (Protobuf)", "FCM"],
              ["iOS", "Pelanggan, peniaga, ejen", ["Swift Package ", c("SevenLinkSupport")], "WebSocket (Protobuf)", "APNs, panggilan PushKit"],
              ["Desktop (Windows, macOS, Linux)", "Ejen", ["Cangkerang Electron bagi meja kerja Web"], "Sama seperti Web", "—"],
              ["Backend anda", "—", ["REST dengan penegasan bertandatangan; lihat panduan Spring Boot"], "—", "—"],
            ] },
          ],
        },
        {
          id: "clients-rules",
          title: "Peraturan untuk setiap klien",
          blocks: [
            { type: "list", items: [
              ["Saluran masa nyata hanya menghantar isyarat ", c("{\"type\":\"sync\"}"), ", bukan kandungan. Apabila menerima isyarat, bersambung atau bersambung semula, ambil ", c("history(after = jujukan)"), " dari jujukan terakhir yang diproses dan buang pendua mengikut jujukan."],
              "Mencipta perbualan, menghantar mesej dan memuat naik lampiran memerlukan kunci permintaan (UUID). Cubaan semula mesti menggunakan kunci yang sama; pelayan menulis sekali sahaja.",
              "Token peminta sah selama 1 jam. Backend anda mengeluarkan token baharu sebelum tamat; penyewa + kind + subject + shop yang sama memulangkan peminta dan sejarah yang sama.",
              "Laporkan jujukan dibaca selepas memaparkan mesej baharu supaya pihak lain melihat Dibaca.",
              "Setiap lampiran sehingga 10 MiB; nota suara boleh dalam WebM, Ogg, MP4, MP3, WAV atau AAC.",
              "Tutup pemerhatian masa nyata apabila aplikasi ke latar belakang; perhati semula dan kejar ketinggalan apabila kembali. Tolakan hanya membangunkan dan memaklumkan.",
            ] },
          ],
        },
        {
          id: "clients-web",
          title: "Web dan H5",
          blocks: [
            { type: "list", items: [
              ["Paling pantas: selepas backend mendapat token, buka ", c("support_url"), " dengan token dalam serpihan ", c("#requester="), " (serpihan tidak sampai ke log pelayan). Hantar item dengan parameter ", c("item_*"), "."],
              ["Antara muka sendiri: gunakan SDK TypeScript. Jalankan ", c("npm run build:sdk"), " dalam ", c("web"), " dan ", c("npm pack"), " dalam ", c("web/sdk"), ", kemudian pasang .tgz dalam bahagian hadapan anda."],
              [c("pageContext()"), " SDK melaporkan halaman, perujuk, bahasa dan zon waktu untuk panel pelawat ejen."],
            ] },
            { type: "p", text: ["Contoh kod ada dalam ", a("Buka sokongan dari klien", "#spring-client-side"), "."] },
          ],
        },
        {
          id: "clients-android",
          title: "Android",
          blocks: [
            { type: "list", items: [
              ["Memerlukan JDK 17 dan Android SDK 36. ", c(":sdk:assembleRelease"), " membina AAR; aplikasi juga bergantung pada ", c("centrifuge-java 0.8.1"), "."],
              "Panggilan SDK adalah menyekat: jalankan pada benang pekerja. Panggilan balik watch berjalan pada benang Centrifuge, jadi tukar ke benang utama untuk mengemas kini UI.",
              ["Panggilan dan makluman mesej menggunakan FCM: tambah ", c("google-services.json"), " ke aplikasi dan panggil ", c("registerDevice"), " selepas log masuk."],
            ] },
            { type: "code", sample: s.androidClient },
          ],
        },
        {
          id: "clients-ios",
          title: "iOS",
          blocks: [
            { type: "list", items: [
              "Memerlukan Xcode 26.1 dan Swift 6.2, iOS 16 atau macOS 13 ke atas. Tambah Swift Package tempatan (direktori ios) dalam Xcode dan pautkan SevenLinkSupport.",
              "Pegang objek yang dipulangkan watch() semasa di latar depan, panggil close() di latar belakang, dan perhati semula serta kejar ketinggalan apabila kembali.",
              ["Makluman mesej menggunakan APNs, panggilan menggunakan PushKit dengan CallKit: panggil ", c("registerDevice"), " selepas log masuk, dengan konfigurasi APNs pelayan pada bundle ID yang sama."],
            ] },
            { type: "code", sample: s.iosClient },
          ],
        },
        {
          id: "clients-desktop",
          title: "Desktop",
          blocks: [
            { type: "p", text: ["Aplikasi desktop ialah cangkerang Electron yang memuatkan meja kerja Web, dengan ciri, kotak pasir dan pengasingan konteks yang sama. Tetapkan ", c("IM_DESKTOP_URL"), " kepada penempatan anda dan jalankan ", c("npm run package"), " pada sistem sasaran untuk membina pemasang."] },
            { type: "code", sample: s.desktopClient },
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
              ["Keluar: objek ", c("outbound"), " peti mel (", c("url"), ", ", c("token"), ", ", c("message_id_domain"), ") menghantar balasan ejen ke gerbang. Meja kerja menunjukkan Dalam baris gilir, Diterima gerbang atau Penghantaran gagal; gerbang mengendalikan penghantaran akhir dan lantunan."],
            ] },
            { type: "code", sample: s.mailConfig },
          ],
        },
        {
          id: "channels-push",
          title: "Pemberitahuan mudah alih",
          blocks: [
            { type: "p", text: ["Tetapkan ", c("IM_PUSH_CONFIG"), " kepada laluan konfigurasi pembekal. APNs menggunakan ", c("key_file"), ", ", c("key_id"), ", ", c("team_id"), ", ", c("topic"), " dan ", c("sandbox"), "; dayakan ", c("pushkit"), " untuk panggilan latar belakang. FCM menggunakan ", c("credentials_file"), " dan ", c("project_id"), ". Klien mendaftarkan token peranti dengan sesi yang telah log masuk."] },
            { type: "code", sample: s.pushConfig },
          ],
        },
        {
          id: "channels-calls",
          title: "Panggilan suara",
          blocks: [
            { type: "p", text: ["Tetapkan ", c("IM_AGORA_APP_ID"), " dan ", c("IM_AGORA_APP_CERTIFICATE"), " untuk mendayakan suara bagi setiap penyewa. Untuk beberapa pembekal atau versi, tetapkan ", c("IM_RTC_CONFIG"), " kepada laluan konfigurasi RTC; gunakan fail yang sama pada setiap replika dan kekalkan versi pembekal sebelumnya sehingga panggilannya selesai."] },
            { type: "code", sample: s.rtcConfig },
            { type: "p", text: "Panggilan berdering sehingga 45 saat, panggilan yang diterima boleh berlangsung sehingga dua jam, dan kelayakan sertai bertahan paling lama dua minit. Sembang teks dan tiket berfungsi tanpa suara." },
          ],
        },
      ],
    },
    {
      id: "monitoring",
      title: "Pemantauan dan metrik",
      sections: [
        {
          id: "monitoring-setup",
          title: "Titik akhir metrik",
          blocks: [
            { type: "p", text: ["Tetapkan ", c("IM_METRICS_ADDR"), " untuk menyajikan metrik Prometheus di ", c("/metrics"), " pada pendengar dalaman yang berasingan. Gerbang awam tidak memproksinya; kikis setiap replika secara terus. ", c("/livez"), " dan ", c("/readyz"), " ialah semakan kesihatan."] },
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
              [[c("http_server_response_size_bytes")], "histogram", "method, route, status", "Saiz respons (baldi 128 × 2ⁿ)"],
              [[c("im_http_request_duration_seconds")], "histogram", "operation, status", "Tempoh permintaan API mengikut operasi OpenAPI"],
              [[c("im_dependency_up")], "gauge", "dependency", "Sama ada prob kebergantungan terkini berjaya"],
              [[c("im_realtime_outbox_pending")], "gauge", "—", "Kedalaman outbox kongsi (gunakan max merentas replika)"],
              [[c("im_realtime_outbox_oldest_seconds")], "gauge", "—", "Umur entri outbox paling lama"],
              [[c("im_realtime_outbox_sample_up")], "gauge", "—", "Sama ada sampel outbox terkini berjaya"],
              [[c("im_websocket_connections")], "gauge", "—", "Sambungan masa nyata yang disahkan pada replika"],
              [[c("im_websocket_limited_total")], "counter", "—", "Jabat tangan, sambungan dan arahan yang ditolak oleh had"],
              [[c("im_websocket_disconnects_total")], "counter", "code", "Pemutusan sambungan masa nyata mengikut kod protokol"],
              [[c("im_websocket_tenant_connections")], "gauge", "tenant", ["Sambungan bagi setiap penyewa, hanya apabila ", c("metrics.tenant_labels"), " dihidupkan"]],
            ] },
            { type: "p", text: ["Label ", c("route"), " ialah corak penghala seperti ", c("/v1/conversations/{id}"), ", atau ", c("unmatched"), "; tidak sekali-kali laluan mentah. Metrik masa jalan Go, proses dan kolam sambungan MySQL juga dieksport. Nisbah ralat 5xx:"] },
            { type: "code", sample: s.errorRatio },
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
              ["\"migrate database\" gagal semasa permulaan", ["Setiap replika menjalankan migrasi tertunda semasa bermula. Jika akaun pangkalan data tidak boleh mengubah skema, tetapkan ", c("IM_AUTO_MIGRATE=off"), " dan jalankan ", c("7link-im migrate"), " dengan akaun yang boleh."]],
              [["401 daripada ", c("platform/sessions")], ["Tandatangan, ID kunci, audiens atau tempoh tamat salah, atau jti sudah digunakan. Semak jam pelayan dan pastikan ", c("IM_PLATFORM_JWKS_URL"), " menyiarkan kunci yang digunakan backend anda."]],
              ["403 semasa mencipta perbualan", ["Sesi diikat kepada giliran dan permintaan menamakan ", c("queue_id"), " lain. Abaikannya atau gunakan giliran yang diikat."]],
              ["Tiada kemas kini langsung, \"Masa nyata tidak tersedia\" dalam konsol", ["Redis tidak dikonfigurasikan atau tidak dapat dicapai (", c("IM_REDIS_URL"), "). Tanpanya tiada masa nyata, kehadiran, pengabaian atau angka pengguna dalam talian."]],
              [[c("/docs"), " mengembalikan 404"], ["Dokumen API dimatikan dengan ", c("IM_API_DOCS=off"), "."]],
              ["Trend kosong sejurus selepas permulaan", "Sampel diambil sekali seminit; titik pertama muncul selepas satu atau dua minit. Minit yang lebih awal dipaparkan sebagai jurang."],
              ["\"Hubungi sokongan platform\" tidak berbuat apa-apa", "Pelayar menyekat tetingkap baharu. Benarkan tetingkap timbul untuk laman sokongan."],
            ] },
          ],
        },
      ],
    },
  ],
};

export default content;
