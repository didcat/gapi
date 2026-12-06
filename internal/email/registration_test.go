package email

import (
	"html"
	"strings"
	"testing"
	"time"
)

func TestRegistration(t *testing.T) {
	const link = "https://api.example.com/register/verify?token=example"

	for _, tc := range []struct{ locale, title, expiry string }{
		{"en", "Verify your email", "1 minute and 30 seconds"},
		{"pt", "Confirme seu e-mail", "1 minuto e 30 segundos"},
		{"ca", "Verifica el teu correu electrònic", "1 minut i 30 segons"},
	} {
		msg, err := Registration(tc.locale, link, 90*time.Second)
		if err != nil {
			t.Fatal(err)
		}

		if msg.Subject != tc.title || !strings.Contains(msg.Text, tc.expiry) || !strings.Contains(msg.Text, link) {
			t.Errorf("invalid %s plain text", tc.locale)
		}

		if !strings.Contains(msg.HTML, `href="`+link+`"`) || !strings.Contains(html.UnescapeString(msg.HTML), tc.expiry) {
			t.Errorf("invalid %s HTML", tc.locale)
		}
	}

	if _, err := Registration("en", "mailto:account@example.com", time.Minute); err == nil {
		t.Error("accepted non-HTTP verification link")
	}

	if _, err := Registration("fr", link, time.Minute); err == nil {
		t.Error("accepted unsupported locale")
	}
}
