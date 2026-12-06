package garmin

import (
	"errors"
	"fmt"
	gc "github.com/barnes-c/go-garminconnect/garminconnect"
)

type Error struct {
	Code    string         `json:"code"`
	Message string         `json:"message"`
	Status  int            `json:"status,omitempty"`
	Details map[string]any `json:"details,omitempty"`
}

func (e *Error) Error() string            { return e.Message }
func failure(code, message string) *Error { return &Error{Code: code, Message: message} }
func statusCode(err error) int {
	var h *httpError
	if errors.As(err, &h) {
		return h.status
	}
	var a *gc.APIError
	if errors.As(err, &a) {
		return a.StatusCode
	}
	if errors.Is(err, gc.ErrUnauthorized) {
		return 401
	}
	if errors.Is(err, gc.ErrRateLimit) {
		return 429
	}
	return 0
}
func SafeError(err error) *Error {
	var own *Error
	if errors.As(err, &own) {
		return own
	}
	status := statusCode(err)
	switch status {
	case 401:
		return failure("needs_login", "Execute fitness-mcp garmin login localmente.")
	case 429:
		message := "Garmin limitou as chamadas (HTTP 429). Não repita o login em sequência."
		var api *gc.APIError
		if errors.As(err, &api) {
			switch api.Path {
			case "https://sso.garmin.com/mobile/api/login":
				message += " Etapa: login SSO mobile."
			case "https://sso.garmin.com/mobile/api/mfa/verifyCode":
				message += " Etapa: verificação MFA."
			case "https://diauth.garmin.com/di-oauth2-service/oauth/token":
				message += " Etapa: emissão/renovação de tokens."
			}
		}
		return failure("rate_limited", message)
	}
	if status >= 400 && status < 500 {
		return &Error{Code: "garmin_rejected", Message: "Garmin recusou a operação.", Status: status}
	}
	return failure("garmin_unavailable", "Falha de comunicação com Garmin Connect; detalhes externos omitidos.")
}
func invalid(field string) error {
	return failure("invalid_arguments", fmt.Sprintf("%s inválido; consulte o schema da ferramenta.", field))
}
