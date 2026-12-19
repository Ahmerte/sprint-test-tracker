package main

import "net/http"

const (
	langCookie = "lang"
	langTR     = "tr"
	langEN     = "en"
)

// detectLang picks the language: ?lang= wins, then the cookie, then Turkish.
// When ?lang= is valid it is also stored in a cookie for later requests.
func detectLang(w http.ResponseWriter, r *http.Request) string {
	if q := r.URL.Query().Get("lang"); q == langTR || q == langEN {
		http.SetCookie(w, &http.Cookie{
			Name: langCookie, Value: q, Path: "/", MaxAge: 365 * 24 * 3600,
			HttpOnly: true, SameSite: http.SameSiteLaxMode,
		})
		return q
	}
	if c, err := r.Cookie(langCookie); err == nil && (c.Value == langTR || c.Value == langEN) {
		return c.Value
	}
	return langTR
}

// messages holds all UI text. Keys must exist in both languages (checked in tests).
var messages = map[string]map[string]string{
	langTR: {
		"dept":             "Bilgisayar Mühendisliği Bölümü",
		"faculty":          "Mühendislik Fakültesi",
		"uni":              "Okan Üniversitesi",
		"nav.home":         "Ana sayfa",
		"nav.chat":         "AI sohbet",
		"nav.mail":         "İletişim",
		"nav.app":          "Kontrol paneli",
		"nav.projects":     "Projeler",
		"nav.login":        "Giriş",
		"nav.logout":       "Çıkış",
		"nav.programs":     "Programlar",
		"nav.research":     "Araştırma",
		"nav.labs":         "Laboratuvarlar",
		"lang.switch":      "English",
		"hero.kicker":      "Öğrenci tanıtım sitesi",
		"hero.title":       "Devreden buluta, mühendisliği birlikte kuruyoruz",
		"hero.body":        "Yazılım sistemleri, gömülü donanım, yapay zekâ ve ağ güvenliği alanlarında öğrenci projelerini tanıtan bir vitrin.",
		"hero.cta":         "AI asistana sor",
		"hero.cta2":        "Bize yazın",
		"console.title":    "canlı durum",
		"intro.title":      "Bölüm hakkında",
		"intro.body":       "Bilgisayar mühendisliği, bir sinyalin devreden geçip kullanıcı ekranında bir sayfaya dönüşene kadar izlediği yolu baştan sona öğretir. Öğrencilerimiz algoritmalardan dağıtık sistemlere kadar her katmanda proje geliştirir.",
		"area.sw":          "Yazılım sistemleri",
		"area.sw.body":     "Algoritmalar, veri yapıları, işletim sistemleri ve ölçeklenebilir yazılım.",
		"area.hw":          "Donanım ve gömülü sistemler",
		"area.hw.body":     "Sayısal tasarım, mikroişlemciler, devre kartları ve gerçek zamanlı yazılım.",
		"area.ai":          "Yapay zekâ ve veri",
		"area.ai.body":     "Makine öğrenmesi, veri analizi ve veriyi ürüne dönüştüren mühendislik.",
		"area.net":         "Ağlar ve güvenlik",
		"area.net.body":    "İletişim protokolleri, bulut altyapısı ve güvenli sistem tasarımı.",
		"chat.title":       "AI sohbet",
		"chat.intro":       "Bölüm, dersler veya projeler hakkında bir soru sorun.",
		"chat.off":         "AI yapılandırılmamış. Bu sayfa, platform AI geçidi bağlandığında çalışır.",
		"chat.placeholder": "Sorunuzu yazın…",
		"chat.send":        "Gönder",
		"chat.error":       "Yanıt alınamadı. Lütfen biraz sonra tekrar deneyin.",
		"mail.title":       "İletişim",
		"mail.intro":       "Mesajınızı bırakın, öğrenci ekibi size dönsün.",
		"mail.off":         "E-posta gönderimi şu an kapalı. Platform e-posta geçidi bağlandığında form çalışır.",
		"mail.name":        "Ad soyad",
		"mail.email":       "E-posta",
		"mail.message":     "Mesaj",
		"mail.send":        "Gönder",
		"mail.ok":          "Teşekkürler, mesajınız gönderildi.",
		"mail.invalid":     "Lütfen tüm alanları geçerli biçimde doldurun.",
		"mail.fail":        "Mesaj gönderilemedi. Lütfen daha sonra tekrar deneyin.",
		"app.title":        "Kontrol paneli",
		"app.intro":        "Bu servise bağlı platform bileşenleri. Yalnızca bağlantı durumu gösterilir; gizli değerler asla gösterilmez.",
		"app.component":    "Bileşen",
		"app.env":          "Ortam değişkeni",
		"app.status":       "Durum",
		"app.linked":       "Bağlı",
		"app.notlinked":    "Bağlı değil",
		"app.services":     "Platform servisleri",
		"app.sso":          "Giriş (SSO)",
		"app.llm":          "AI geçidi",
		"app.mail":         "E-posta geçidi",
		"app.user":         "Oturum",
		"app.anon":         "Giriş yapılmadı (SSO kapalı)",
		"footer.note":      "Unofficial student demo. Not affiliated with Okan University.",
		"footer.fonts":     "Red Hat Display ve Red Hat Text yazı tipleri SIL Open Font License ile kullanılmıştır.",
	},
	langEN: {
		"dept":             "Department of Computer Engineering",
		"faculty":          "Faculty of Engineering",
		"uni":              "Okan University",
		"nav.home":         "Home",
		"nav.chat":         "AI chat",
		"nav.mail":         "Contact",
		"nav.app":          "Control panel",
		"nav.projects":     "Projects",
		"nav.login":        "Sign in",
		"nav.logout":       "Sign out",
		"nav.programs":     "Programs",
		"nav.research":     "Research",
		"nav.labs":         "Labs",
		"lang.switch":      "Türkçe",
		"hero.kicker":      "Student showcase",
		"hero.title":       "From circuit to cloud, we build engineering together",
		"hero.body":        "A showcase of student projects in software systems, embedded hardware, artificial intelligence and network security.",
		"hero.cta":         "Ask the AI assistant",
		"hero.cta2":        "Write to us",
		"console.title":    "live status",
		"intro.title":      "About the department",
		"intro.body":       "Computer engineering teaches the whole path a signal takes, from a circuit to a page on a user's screen. Our students build projects at every layer, from algorithms to distributed systems.",
		"area.sw":          "Software systems",
		"area.sw.body":     "Algorithms, data structures, operating systems and software that scales.",
		"area.hw":          "Hardware and embedded systems",
		"area.hw.body":     "Digital design, microprocessors, circuit boards and real-time software.",
		"area.ai":          "AI and data",
		"area.ai.body":     "Machine learning, data analysis and the engineering that turns data into products.",
		"area.net":         "Networks and security",
		"area.net.body":    "Communication protocols, cloud infrastructure and secure system design.",
		"chat.title":       "AI chat",
		"chat.intro":       "Ask a question about the department, courses or projects.",
		"chat.off":         "AI not configured. This page works once the platform AI gateway is linked.",
		"chat.placeholder": "Type your question…",
		"chat.send":        "Send",
		"chat.error":       "No answer came back. Please try again shortly.",
		"mail.title":       "Contact",
		"mail.intro":       "Leave a message and the student team will get back to you.",
		"mail.off":         "Email sending is disabled for now. The form works once the platform mail gateway is linked.",
		"mail.name":        "Full name",
		"mail.email":       "Email",
		"mail.message":     "Message",
		"mail.send":        "Send",
		"mail.ok":          "Thank you, your message was sent.",
		"mail.invalid":     "Please fill in every field correctly.",
		"mail.fail":        "The message could not be sent. Please try again later.",
		"app.title":        "Control panel",
		"app.intro":        "Platform components linked to this service. Only link status is shown; secret values are never shown.",
		"app.component":    "Component",
		"app.env":          "Environment variable",
		"app.status":       "Status",
		"app.linked":       "Linked",
		"app.notlinked":    "Not linked",
		"app.services":     "Platform services",
		"app.sso":          "Sign-in (SSO)",
		"app.llm":          "AI gateway",
		"app.mail":         "Mail gateway",
		"app.user":         "Session",
		"app.anon":         "Not signed in (SSO off)",
		"footer.note":      "Unofficial student demo. Not affiliated with Okan University.",
		"footer.fonts":     "Red Hat Display and Red Hat Text fonts are used under the SIL Open Font License.",
	},
}

// T returns a translator for one language, falling back to Turkish.
func T(lang string) func(string) string {
	m, ok := messages[lang]
	if !ok {
		m = messages[langTR]
	}
	return func(key string) string {
		if v, ok := m[key]; ok {
			return v
		}
		return key
	}
}
