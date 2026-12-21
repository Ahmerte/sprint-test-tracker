# Emirhan: AI kullanım günlüğü

Bölüm: FR-14–17 (sprint).

| Tarih | Araç | Görev | Benim değiştirdiğim | AI'ın yaptığı bir hata |
|---|---|---|---|---|
| 2026-12-21 | Claude Code (Opus 5.5) | FR-14–17: sprint oluştur/düzenle, sprinte gereksinim ekle/çıkar, planned → active → completed geçişleri; ekranlar, JSON API, SQL, saf doğrulama fonksiyonları ve testler | Önce iskeletin prompttaki gibi olup olmadığını kontrol ettirdim ve planı onayladıktan sonra yazdırdım; sprint adının proje içinde büyük/küçük harf duyarsız benzersiz olmasını ben seçtim (projelerdeki kuralla aynı); commit atmadan önce DB testlerinin yerel PostgreSQL 17 (Docker) üzerinde çalıştırılmasını istedim, hepsi geçti; ekran görüntüleri, commit, push ve PR #7 de bu oturumda yapıldı | Kendi JSON testine Mert'in `skeleton_test.go` dosyasında zaten olan `TestSprintJSONDates` adını verdi ve paket derlenmedi (`redeclared in this block`); test `TestSprintListItemJSON` olarak yeniden adlandırıldı. Ayrıca ad değiştirmek için kullandığı PowerShell komutu dosyaya gerçek satır sonu yerine `\n` yazdı ve dosyayı bozdu; elle düzeltildi |
