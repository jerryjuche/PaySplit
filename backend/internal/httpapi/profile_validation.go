package httpapi

import (
	"errors"
	"net/http"
	"strings"

	"github.com/jerryjuche/paysplit/backend/internal/store"
)

var (
	errInvalidCountry = errors.New("Enter a valid two-letter country code.")
	errInvalidPhone   = errors.New("Enter a valid phone number.")
)

func normalizeCountry(raw string) (string, error) {
	country := strings.ToUpper(strings.TrimSpace(raw))
	if len(country) != 2 {
		return "", errInvalidCountry
	}
	for i := 0; i < len(country); i++ {
		if country[i] < 'A' || country[i] > 'Z' {
			return "", errInvalidCountry
		}
	}
	return country, nil
}

func normalizePhone(country, raw string) (string, error) {
	phone := strings.TrimSpace(raw)
	phone = strings.NewReplacer(" ", "", "-", "", "(", "", ")", "", ".", "").Replace(phone)

	if country == "NG" {
		switch {
		case strings.HasPrefix(phone, "+234"):
			if len(phone) == 14 && allDigits(phone[4:]) {
				return phone, nil
			}
		case strings.HasPrefix(phone, "234"):
			if len(phone) == 13 && allDigits(phone[3:]) {
				return "+" + phone, nil
			}
		case strings.HasPrefix(phone, "0"):
			if len(phone) == 11 && allDigits(phone) {
				return "+234" + phone[1:], nil
			}
		}
		return "", errInvalidPhone
	}

	if strings.HasPrefix(phone, "+") && len(phone) >= 9 && len(phone) <= 16 && allDigits(phone[1:]) {
		return phone, nil
	}
	return "", errInvalidPhone
}

func allDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// requireKYCProfile enforces the profile prerequisites for identity checks.
// Country support is intentionally narrower than profile storage: profiles may
// be saved for any ISO-shaped country, but KYC is Nigeria-only for now.
func (a *API) requireKYCProfile(w http.ResponseWriter, r *http.Request) (store.User, bool) {
	user, ok := a.requireEmailVerified(w, r)
	if !ok {
		return store.User{}, false
	}
	if strings.TrimSpace(user.Country) == "" || strings.TrimSpace(user.Phone) == "" {
		writeError(w, http.StatusForbidden, "PROFILE_INCOMPLETE", "Add your country and phone number before identity verification.")
		return store.User{}, false
	}
	if !strings.EqualFold(user.Country, "NG") {
		writeError(w, http.StatusUnprocessableEntity, "country_not_supported", "Identity verification is currently available in Nigeria only.")
		return store.User{}, false
	}
	return user, true
}
