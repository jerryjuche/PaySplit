package httpapi

import (
	_ "embed"
	"net/http"
)

//go:embed kyc_test_page.html
var kycTestPageHTML string

// kycTestPage is a no-build browser harness for the live hosted KYC flow. It
// reuses customer tokens from the Auth Lab and never exposes server secrets.
func (a *API) kycTestPage(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Robots-Tag", "noindex, nofollow")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Permissions-Policy", `camera=(self "https://identity.dojah.io"), microphone=(self "https://identity.dojah.io"), geolocation=()`)
	w.Header().Set("Content-Security-Policy",
		"default-src 'none'; "+
			"base-uri 'none'; form-action 'self'; frame-ancestors 'none'; "+
			"script-src 'unsafe-inline' https://widget.dojah.io; "+
			"style-src 'unsafe-inline' https://widget.dojah.io; "+
			"connect-src 'self' https://*.dojah.io; "+
			"img-src 'self' data: https://*.dojah.io; "+
			"font-src 'self' data: https://*.dojah.io; "+
			"frame-src https://*.dojah.io; "+
			"media-src https://*.dojah.io")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(kycTestPageHTML))
}
