# Adnan: AI kullanım günlüğü

| Tarih | Araç | Görev | Benim değiştirdiğim | AI'ın yaptığı bir hata |
|---|---|---|---|---|
| 2026-12-19 | Claude (Opus 5.5) | FR-01–03: proje ekranları, API, SQL, doğrulama ve testler | Dal adının İngilizce olmasını istedim (`feature/projeler` yerine `feature/projects`) | Sayfa dili Türkçe olduğu için tablo başlığı büyük harfe çevrilince "DESCRİPTİON" çıktı; ekran görüntüsünde fark edildi, içerik `lang="en"` yapıldı. Aynı ad kontrolü de tek başına iki eş zamanlı kaydı engellemiyordu; veritabanına benzersiz indeks eklendi (002 migration) |
| 2026-12-20 | Claude (Opus 5.5) | FR-04–08: epic, gereksinim, kabul kriterleri, filtre, bağlı testler | (doldur) | Geniş tablolar telefonda sayfayı yana taşırıyordu; testler bunu yakalamadı, tarayıcıda denenince görüldü ve tablo kaydırılabilir bir kutuya alındı |
