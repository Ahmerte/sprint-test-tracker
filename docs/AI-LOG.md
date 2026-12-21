# AI kullanım günlüğü

| Tarih | Araç | Görev | Bizim değiştirdiğimiz | AI'ın yaptığı bir hata |
|---|---|---|---|---|
| 2026-12-12 | Claude (Opus 5.5) | İlk sürüm: Go sunucusu, sayfalar, tasarım, Dockerfile, testler | Kodda elle değişiklik yapmadık. Kodun doğrudan `main`'e gönderilmesine Mert karar verdi | Şablonlarda `.T "key"` çağrısı alan olarak tanımlandığı için render hatası verdi; `pageData.T` metoduna çevrildi. İkinci hata: 1200px altında ikincil menüyü gizleyen CSS kuralı daha güçlü bir seçici yüzünden çalışmadı; ekran görüntüsüyle yakalanıp düzeltildi. |
| 2026-12-12 | Claude (Opus 5.5) | VibeHub belgelerine uyum: giriş, AI, e-posta değişkenleri; imaj taraması düzeltmesi | Kodda elle değişiklik yapmadık. AI, VibeHub'a erişemediği için platform belgelerini ve başarısız taramanın loglarını Mert verdi; düzeltme bunlara göre yapıldı ve push'u Mert onayladı | İlk sürümde VibeHub belgeleri olmadan `VK_*` adlarını ve giriş yöntemini tahmin etti; giriş akışı tamamen yanlıştı (başlık okuyan forward-auth sanmıştı). |
