package staff

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	authService "app/internal/application/staff/auth"
	"app/internal/auth"
	"app/internal/responsecodes"

	"github.com/go-chi/chi/v5"
)

// SendRegistrationLink generates a registration link, and if the provided email isn't taken,
// sends a registration email.
func (h *Handler) SendRegistrationLink(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// Payload
	type Payload struct {
		Email string `json:"email"`
	}
	var p Payload

	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&p); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	err := h.App.Staff.Auth.SendRegistrationLink(ctx, &authService.SendRegistrationLinkInput{
		Email: p.Email,
	})

	switch {
	case err == nil:
		w.WriteHeader(http.StatusNoContent)

	case errors.Is(err, authService.ErrUnprocessableEntity):
		w.WriteHeader(http.StatusUnprocessableEntity)

	default:
		w.WriteHeader(http.StatusInternalServerError)
	}
}

// CheckRegistrationToken checks whether the given registration token is valid
// and returns the email associated with it.
func (h *Handler) CheckRegistrationToken(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	token := chi.URLParam(r, "token")

	res, err := h.App.Staff.Auth.CheckRegistrationToken(ctx, &authService.CheckRegistrationTokenInput{
		Token: token,
	})
	if err != nil {
		switch {
		case errors.Is(err, authService.ErrNotFound):
			w.WriteHeader(http.StatusNotFound)

		default:
			w.WriteHeader(http.StatusInternalServerError)
		}

		return
	}

	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"email": res.Email,
	})
}

// Register - Main handler for user registration.
// Validation rules:
// Name - min 1, max 128
// Phone - min 3, max 32
// Password - min 8, no max
func (h *Handler) Register(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// Payload
	type Payload struct {
		Name     string `json:"name"`
		Phone    string `json:"phone"`
		Password string `json:"password"`
	}
	var p Payload

	// Decode
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&p); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	token := chi.URLParam(r, "token")

	err := h.App.Staff.Auth.Register(ctx, &authService.RegisterInput{
		Name:              p.Name,
		Phone:             p.Phone,
		Password:          p.Password,
		RegistrationToken: token,
	})
	if err != nil {
		switch {
		case errors.Is(err, authService.ErrUnprocessableEntity):
			w.WriteHeader(http.StatusUnprocessableEntity)

		case errors.Is(err, authService.ErrNotFound):
			w.WriteHeader(http.StatusNotFound)

		default:
			w.WriteHeader(http.StatusInternalServerError)
		}
	}

	w.WriteHeader(http.StatusCreated)
}

// Login - Main handler for user login.
// Validation rules:
// Email - min 5, max 254
// Password - min 8, no max
func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// Get user agent & IP
	userAgent := r.Header.Get("User-Agent")
	forwardedFor := r.Header.Get("X-Forwarded-For")
	var ip *string
	if forwardedFor != "" {
		ip = &forwardedFor
	}

	// Payload
	type Payload struct {
		Email        string `json:"email"`
		Password     string `json:"password"`
		StayLoggedIn bool   `json:"stayLoggedIn"`
	}
	var p Payload

	// Decode
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&p); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	res, err := h.App.Staff.Auth.Login(ctx, &authService.LoginInput{
		Email:        p.Email,
		Password:     p.Password,
		StayLoggedIn: p.StayLoggedIn,
		IP:           ip,
		UserAgent:    userAgent,
	})
	if err != nil {
		switch {
		case errors.Is(err, authService.ErrUnprocessableEntity):
			w.WriteHeader(http.StatusUnprocessableEntity)

		case errors.Is(err, authService.ErrUnauthorized):
			w.WriteHeader(http.StatusUnauthorized)
		}

		return
	}

	switch res.Type {
	case authService.LoginResultSuccess:
		_ = json.NewEncoder(w).Encode(map[string]any{
			"token": res.Token,
		})

	case authService.LoginResultTwoFactor:
		_ = json.NewEncoder(w).Encode(map[string]any{
			"twoFactorChallenge": map[string]any{
				"token":     res.TwoFactorChallenge.Token,
				"purpose":   res.TwoFactorChallenge.Purpose,
				"expiresAt": res.TwoFactorChallenge.ExpiresAt,
			},
		})
	}
}

// CheckToken checks whether the given token is valid and not expired.
// It will only return a 204 if the token is valid.
func (h *Handler) CheckToken(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// Get token & hash
	token := r.Header.Get("Authorization")
	if token == "" {
		w.WriteHeader(http.StatusUnauthorized)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"code": responsecodes.ErrorCodeNoToken,
		})
		return
	}
	token = strings.TrimPrefix(token, "Bearer ")

	valid, err := h.App.Staff.Auth.CheckToken(ctx, &authService.CheckTokenInput{
		Token: token,
	})
	if err != nil {
		switch {
		case errors.Is(err, authService.ErrUnauthorized):
			w.WriteHeader(http.StatusUnauthorized)

		default:
			w.WriteHeader(http.StatusInternalServerError)
		}

		return
	}

	if !valid {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// SendPasswordResetEmail sends a password reset link ("forgot password") to the user's email address.
func (h *Handler) SendPasswordResetEmail(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// Payload
	type Payload struct {
		Email string `json:"email"`
	}
	var p Payload

	// Decode
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&p); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	err := h.App.Staff.Auth.SendPasswordResetEmail(ctx, &authService.SendPasswordResetEmailInput{Email: p.Email})
	if err != nil {
		switch {
		case errors.Is(err, authService.ErrUnprocessableEntity):
			w.WriteHeader(http.StatusUnprocessableEntity)
			_ = json.NewEncoder(w).Encode(map[string]any{"code": responsecodes.ErrorCodeInvalidEmail})
		default:
			w.WriteHeader(http.StatusInternalServerError)
		}
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) ResetPassword(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// Get reset token
	token := chi.URLParam(r, "token")
	if token == "" {
		w.WriteHeader(http.StatusUnauthorized)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"code": responsecodes.ErrorCodeNoToken,
		})
		return
	}

	// Payload
	type Payload struct {
		NewPassword string `json:"newPassword"`
	}
	var p Payload

	// Decode
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&p); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	err := h.App.Staff.Auth.ResetPassword(ctx, &authService.ResetPasswordInput{Token: token, NewPassword: p.NewPassword})
	if err != nil {
		switch {
		case errors.Is(err, authService.ErrUnprocessableEntity):
			w.WriteHeader(http.StatusUnprocessableEntity)
		case errors.Is(err, authService.ErrUnauthorized):
			w.WriteHeader(http.StatusUnauthorized)
			_ = json.NewEncoder(w).Encode(map[string]any{"code": responsecodes.ErrorCodeInvalidToken})
		default:
			w.WriteHeader(http.StatusInternalServerError)
		}
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	tokenHash, err := auth.TokenToHash(w, r)
	if err != nil {
		return
	}
	err = h.App.Staff.Auth.Logout(ctx, &authService.LogoutInput{TokenHash: tokenHash})
	if err != nil {
		switch {
		case errors.Is(err, authService.ErrUnauthorized):
			w.WriteHeader(http.StatusUnauthorized)
			_ = json.NewEncoder(w).Encode(map[string]any{"code": responsecodes.ErrorCodeInvalidToken})
		default:
			w.WriteHeader(http.StatusInternalServerError)
		}
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) ListSessions(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	userID, err := auth.TokenToUserID(ctx, w, r, h.DB)
	if err != nil {
		return
	}
	tokenHash, err := auth.TokenToHash(w, r)
	if err != nil {
		return
	}

	res, err := h.App.Staff.Auth.ListSessions(ctx, &authService.ListSessionsInput{
		UserID: userID, TokenHash: tokenHash,
	})
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	sessions := make([]map[string]any, 0, len(res.Sessions))
	for _, session := range res.Sessions {
		sessions = append(sessions, map[string]any{
			"id": strconv.FormatInt(session.ID, 10),
			"ip": session.IP, "userAgent": session.UserAgent,
			"createdAt": session.CreatedAt, "expiresAt": session.ExpiresAt, "current": session.Current,
		})
	}
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(map[string]any{"sessions": sessions})
}

func (h *Handler) LogoutSession(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	userID, err := auth.TokenToUserID(ctx, w, r, h.DB)
	if err != nil {
		return
	}
	tokenHash, err := auth.TokenToHash(w, r)
	if err != nil {
		return
	}
	sessionID, err := strconv.ParseInt(chi.URLParam(r, "sessionID"), 10, 64)
	if err != nil || sessionID <= 0 {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	type Payload struct {
		Password string `json:"password"`
	}
	var p Payload
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&p); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	res, err := h.App.Staff.Auth.LogoutSession(ctx, &authService.LogoutSessionInput{
		UserID: userID, SessionID: sessionID, TokenHash: tokenHash, Password: p.Password,
	})
	if err != nil {
		switch {
		case errors.Is(err, authService.ErrUnauthorized):
			w.WriteHeader(http.StatusUnauthorized)
			_ = json.NewEncoder(w).Encode(map[string]any{"code": responsecodes.ErrorCodeIncorrectPassword})
		case errors.Is(err, authService.ErrUnprocessableEntity):
			w.WriteHeader(http.StatusUnprocessableEntity)
		case errors.Is(err, authService.ErrNotFound):
			w.WriteHeader(http.StatusNotFound)
		default:
			w.WriteHeader(http.StatusInternalServerError)
		}
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(map[string]any{"current": res.Current})
}

func (h *Handler) EnableTwoFactor(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	userID, err := auth.TokenToUserID(ctx, w, r, h.DB)
	if err != nil {
		return
	}
	res, err := h.App.Staff.Auth.EnableTwoFactor(ctx, &authService.EnableTwoFactorInput{UserID: userID})
	if err != nil {
		switch {
		case errors.Is(err, authService.ErrForbidden):
			w.WriteHeader(http.StatusForbidden)
		case errors.Is(err, authService.ErrConflict):
			w.WriteHeader(http.StatusConflict)
		default:
			w.WriteHeader(http.StatusInternalServerError)
		}
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"url": res.URL})
}

func (h *Handler) VerifyTwoFactor(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	userID, err := auth.TokenToUserID(ctx, w, r, h.DB)
	if err != nil {
		return
	}

	type payload struct {
		TOTP string `json:"code"`
	}
	var p payload

	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&p); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	res, err := h.App.Staff.Auth.VerifyTwoFactor(ctx, &authService.VerifyTwoFactorInput{UserID: userID, TOTP: p.TOTP})
	if err != nil {
		switch {
		case errors.Is(err, authService.ErrUnprocessableEntity):
			w.WriteHeader(http.StatusUnprocessableEntity)
		case errors.Is(err, authService.ErrForbidden):
			w.WriteHeader(http.StatusForbidden)
		case errors.Is(err, authService.ErrUnauthorized):
			w.WriteHeader(http.StatusUnauthorized)
		default:
			w.WriteHeader(http.StatusInternalServerError)
		}
		return
	}
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]any{"codes": res.Codes})
}

func (h *Handler) DisableTwoFactor(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	userID, err := auth.TokenToUserID(ctx, w, r, h.DB)
	if err != nil {
		return
	}

	type payload struct {
		TOTP     string `json:"code"`
		Password string `json:"password"`
	}
	var p payload

	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&p); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	err = h.App.Staff.Auth.DisableTwoFactor(ctx, &authService.DisableTwoFactorInput{UserID: userID, TOTP: p.TOTP, Password: p.Password})
	if err != nil {
		switch {
		case errors.Is(err, authService.ErrUnprocessableEntity):
			w.WriteHeader(http.StatusUnprocessableEntity)
		case errors.Is(err, authService.ErrForbidden):
			w.WriteHeader(http.StatusForbidden)
		case errors.Is(err, authService.ErrUnauthorized):
			w.WriteHeader(http.StatusUnauthorized)
		default:
			w.WriteHeader(http.StatusInternalServerError)
		}
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) RecoverTwoFactor(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	type payload struct {
		RecoveryCode string `json:"recoveryCode"`
	}
	var p payload

	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&p); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	err := h.App.Staff.Auth.RecoverTwoFactor(ctx, &authService.RecoverTwoFactorInput{RecoveryCode: p.RecoveryCode})
	if err != nil {
		switch {
		case errors.Is(err, authService.ErrNotFound):
			w.WriteHeader(http.StatusNotFound)
			_ = json.NewEncoder(w).Encode(map[string]any{"code": responsecodes.ErrorCodeInvalidRecoveryCode})
		default:
			w.WriteHeader(http.StatusInternalServerError)
		}
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
