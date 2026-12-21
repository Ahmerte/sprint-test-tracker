# Mert: AI kullanım günlüğü

| Tarih | Araç | Görev | Benim değiştirdiğim | AI'ın yaptığı bir hata |
|---|---|---|---|---|
| 2026-12-19 | Claude (Opus 5.5) | Ortak iskelet: şema, migration, Store, ortak tipler, API yardımcıları, durum fonksiyonu taslakları, kişi başına rota dosyaları | Kodda elle değişiklik yapmadım. Adnan'ın incelemesinde istediği üç değişikliği ekletip push onayını verdim: derlenmiş dosyanın repodan silinmesi, aktif proje adları için benzersiz indeks (002 migration), Docker build'inde `go test`. PR #1'i birleştirdim | `go get` en yeni pgx'i çekince `go.mod` Go 1.25'e yükseldi; ekipte Go 1.24 olduğu için pgx v5.7.5'e geri alındı. Ayrıca `writeJSON` zaten `chat.go`'da vardı, ikinci tanım derlemeyi kırdı; tek tanıma indirildi. |
| 2026-12-21 | Claude (Opus 5.6) | README, ana sayfa ve menünün tanıtım sitesinden projeye uyarlanması | Kodda ve metinde elle değişiklik yapmadım. İşi ben istedim ve PR #9'u birleştirdim. Murat'ın kısmı birleşince "Geliştiriliyor" notlarının kaldırılmasını (PR #12) ve yeni sürümün yayına alınmasını onayladım | AI'ın ilk sürümde yazdığı telefon görünümünde üst menü ekranın kenarına yapışıktı; testler bunu yakalamadı, ekran görüntüsünde görülüp düzeltildi |

"Benim değiştirdiğim" sütununun taslağını Claude, commit geçmişinden ve proje konuşmalarından çıkardı; Mert onayladı.
