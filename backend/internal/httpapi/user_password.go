package httpapi

import (
	"net/http"

	"golang.org/x/crypto/bcrypt"
)

// changePassword lets a signed-in customer change their own password.
func (a *API) changePassword(w http.ResponseWriter, r *http.Request) {
	user, ok := a.requireEmailVerified(w, r)
	if !ok {
		return
	}
	var req struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	if len(req.NewPassword) < 8 {
		writeError(w, http.StatusBadRequest, "weak_password", "The password must have at least 8 characters.")
		return
	}
	if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.CurrentPassword)) != nil {
		writeError(w, http.StatusUnauthorized, "invalid_credentials", "Current password is wrong.")
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(req.NewPassword), 12)
	if err != nil {
		a.fail(w, "hash password", err)
		return
	}
	if err := a.db.SetPassword(r.Context(), user.ID, string(hash)); err != nil {
		a.fail(w, "set password", err)
		return
	}
	a.audit(r, "user.password.change", "user", user.ID, nil)
	writeJSON(w, http.StatusOK, map[string]string{"status": "password_changed"})
}
