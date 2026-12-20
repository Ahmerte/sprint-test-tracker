# Adnan: AI kullanım günlüğü

| Tarih | Araç | Görev | Benim değiştirdiğim | AI'ın yaptığı bir hata |
|---|---|---|---|---|
| 2026-12-19 | Claude (Opus 5.5) | FR-01–03: proje ekranları, API, SQL, doğrulama ve testler | Dal adının İngilizce olmasını istedim (`feature/projeler` yerine `feature/projects`) | Sayfa dili Türkçe olduğu için tablo başlığı büyük harfe çevrilince "DESCRİPTİON" çıktı; ekran görüntüsünde fark edildi, içerik `lang="en"` yapıldı. Aynı ad kontrolü de tek başına iki eş zamanlı kaydı engellemiyordu; veritabanına benzersiz indeks eklendi (002 migration) |
| 2026-12-20 | Claude (Opus 5.5) | FR-04–08: epic, gereksinim, kabul kriterleri, filtre, bağlı testler | - | Geniş tablolar telefonda sayfayı yana taşırıyordu; testler bunu yakalamadı, tarayıcıda denenince görüldü ve tablo kaydırılabilir bir kutuya alındı |
| 2026-12-20 | Claude (Opus 5.5) | PR #3: `go.mod`'daki güvenlik açıklarını kapatmak | - | `x/crypto` paketini de yeni sürüme çıkarmayı önerdi; `go mod tidy` pakete artık gerek olmadığını gösterdi ve kaldırdı |
| 2026-12-20 | Claude (Opus 5.5) | PR #4: yeni sürümden sonra eski stilin görünmesi | - | İlk önerisi adrese elle `?v=2` yazmaktı, her değişiklikte unutulabilirdi; dosya içeriğinden otomatik üretilen koda çevrildi |
