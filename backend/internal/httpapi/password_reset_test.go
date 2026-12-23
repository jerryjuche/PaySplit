package httpapi

import (
	"strings"
	"testing"
)

func TestPasswordResetLinkPointsToWebApp(t *testing.T) {
	if got := passwordResetLink("https://paysplit.test/", "abc123", false); got != "https://paysplit.test/reset-password?token=abc123" {
		t.Fatalf("customer reset link = %q", got)
	}
	if got := passwordResetLink("https://paysplit.test", "abc 123", true); got != "https://paysplit.test/reset-password?token=abc+123&admin=1" {
		t.Fatalf("admin reset link = %q", got)
	}
}

func TestPasswordResetEmailBodyIncludesEscapedLinkAndToken(t *testing.T) {
	link := "https://paysplit.test/reset-password?token=abc123&source=email"
	token := "abc123"
	body := passwordResetEmailBody(link, token, `<Admin & Co>`)

	for _, want := range []string{
		"&lt;Admin &amp; Co&gt;",
		"https://paysplit.test/reset-password?token=abc123&amp;source=email",
		"abc123",
		"expires in 1 hour",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("email body missing %q: %s", want, body)
		}
	}
	if strings.Contains(body, "<Admin & Co>") {
		t.Fatal("email body contains an unescaped name")
	}
}

func TestPasswordResetEmailBodyFallsBackToGenericGreeting(t *testing.T) {
	body := passwordResetEmailBody("https://paysplit.test/reset-password?token=abc", "abc", "   ")
	if !strings.Contains(body, "Hi there,") {
		t.Fatalf("email body missing generic greeting: %s", body)
	}
}
