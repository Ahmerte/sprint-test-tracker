# Umut: AI kullanım günlüğü

Muhammed Umut Varol, 220218040. Bölüm: FR-09–13 (test case ve adımlar).

| Tarih | Araç | Görev | Benim değiştirdiğim | AI'ın yaptığı bir hata |
|---|---|---|---|---|
| 2026-12-20 | Claude (Sonnet 5.5) | FR-09–13: test case oluştur/düzenle, sıralı adımlar, sırala/sil, kopyala; ekranlar, API, SQL, doğrulama ve testler | Testlerin makinede Go kurmadan Docker ile (golang + PostgreSQL) çalışmasını seçtim; adımın ve numaramın dosya başlıklarına ve bu günlüğe yazılmasını istedim; dalı kendim push edeceğim | Form hatalarını ayırt etmek için önce hata metninde `" is required"` / `" must be "` arayan kırılgan bir fonksiyon yazmıştı (hata metni değişirse form yerine 500 dönerdi). Hata türünü ayıran `inputError` tipine ve "önce doğrula, sonra kaydet" akışına çevrildi. Ayrıca "test case ve adımlar tek transaction" testi başta hiçbir şeyi kanıtlamıyordu (olmayan gereksinimle 404 alıyordu); ikinci adımda hata veren geçici bir PostgreSQL tetikleyicisiyle yeniden yazıldı |
