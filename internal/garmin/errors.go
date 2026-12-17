package garmin

import (
	"context"
	"errors"
	"fmt"
	gc "github.com/barnes-c/go-garminconnect/garminconnect"
	"net"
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
	var network net.Error
	if errors.As(err, &network) || errors.Is(err, context.Canceled) {
		return 0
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
	if errors.Is(err, gc.ErrMFARequired) {
		return failure("mfa_unsupported", "Infelizmente ainda não suportamos MFA. Por favor, entre em contato com o time do MyFitness.")
	}
	if errors.Is(err, gc.ErrCaptchaRequired) {
		return failure("captcha_required", "O Garmin solicitou uma verificação adicional. Tente conectar novamente mais tarde.")
	}
	var api *gc.APIError
	if errors.As(err, &api) && api.StatusCode == 400 && api.Path == "https://diauth.garmin.com/di-oauth2-service/oauth/token" {
		return failure("needs_login", "Conecte ou reconecte o Garmin na página da sua conta.")
	}
	status := statusCode(err)
	switch status {
	case 401:
		return failure("needs_login", "Reconecte sua conta Garmin. No servidor local, execute fitness-mcp garmin login.")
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
