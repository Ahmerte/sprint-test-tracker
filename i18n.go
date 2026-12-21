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
		"uni":              "Okan Üniversitesi",
		"course":           "CENG413 dönem projesi",
		"nav.home":         "Ana sayfa",
		"nav.chat":         "AI sohbet",
		"nav.mail":         "İletişim",
		"nav.app":          "Kontrol paneli",
		"nav.projects":     "Projeler",
		"nav.login":        "Giriş",
		"nav.logout":       "Çıkış",
		"lang.switch":      "English",
		"hero.title":       "Gereksinimden test sonucuna kadar her adımı izleyin",
		"hero.body":        "Sprint Test Tracker bir projenin gereksinimlerini, sprintlerini ve testlerini birbirine bağlı tutar. Gereksinimin durumu elle girilmez, test sonuçlarından türetilir.",
		"hero.cta":         "Projelere git",
		"hero.cta2":        "Yeni proje oluştur",
		"ex.title":         "Örnek",
		"ex.epic":          "Ödeme",
		"ex.req":           "Kredi kartıyla ödeme",
		"ex.test1":         "Geçerli kartla ödeme yapılır",
		"ex.test2":         "Süresi dolmuş kart reddedilir",
		"ex.note":          "Tek bir adım başarısız olunca test de gereksinim de Failed olur.",
		"flow.title":       "Nasıl çalışır",
		"flow.wip":         "Geliştiriliyor",
		"flow.1":           "Proje ve epic",
		"flow.1.body":      "Projeyi açın, büyük iş başlıklarını epic olarak girip öncelik verin.",
		"flow.2":           "Gereksinim",
		"flow.2.body":      "Her epic altına gereksinimleri ve kabul kriterlerini yazın.",
		"flow.3":           "Test case",
		"flow.3.body":      "Gereksinime bağlı test case'leri sıralı adımlarla hazırlayın.",
		"flow.4":           "Sprint",
		"flow.4.body":      "Gereksinimleri sprinte ekleyin ve sprinti başlatın.",
		"flow.5":           "Çalıştırma ve pano",
		"flow.5.body":      "Testi çalıştırıp her adımın sonucunu girin. Gereksinim durumu ve sprint panosu bu sonuçlara göre değişir.",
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
		"uni":              "Okan University",
		"course":           "CENG413 term project",
		"nav.home":         "Home",
		"nav.chat":         "AI chat",
		"nav.mail":         "Contact",
		"nav.app":          "Control panel",
		"nav.projects":     "Projects",
		"nav.login":        "Sign in",
		"nav.logout":       "Sign out",
		"lang.switch":      "Türkçe",
		"hero.title":       "Follow every requirement through to its test result",
		"hero.body":        "Sprint Test Tracker keeps a project's requirements, sprints and tests linked together. Nobody types in a requirement's status; it is derived from the test results.",
		"hero.cta":         "Go to projects",
		"hero.cta2":        "Create a project",
		"ex.title":         "Example",
		"ex.epic":          "Checkout",
		"ex.req":           "Pay with credit card",
		"ex.test1":         "A valid card is accepted",
		"ex.test2":         "An expired card is rejected",
		"ex.note":          "One failed step makes both the test and the requirement Failed.",
		"flow.title":       "How it works",
		"flow.wip":         "In development",
		"flow.1":           "Project and epics",
		"flow.1.body":      "Open a project, add the main areas of work as epics and set their priority.",
		"flow.2":           "Requirements",
		"flow.2.body":      "Write requirements and acceptance criteria under each epic.",
		"flow.3":           "Test cases",
		"flow.3.body":      "Prepare test cases with ordered steps, linked to a requirement.",
		"flow.4":           "Sprint",
		"flow.4.body":      "Add requirements to a sprint and start it.",
		"flow.5":           "Runs and board",
		"flow.5.body":      "Run a test and record a result for each step. The requirement status and the sprint board follow from those results.",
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
