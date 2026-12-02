package errors

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	resppkg "sandbox/shared/response"
)

type ErrorCode struct {
	Key         string
	Description string
}

var ErrorCodes = map[string]ErrorCode{
	"invalid_json":          {"invalid_json", "Invalid JSON format."},
	"validation_failed":     {"validation_failed", "Validation failed."},
	"rate_limit_exceeded":   {"rate_limit_exceeded", "Too many requests."},
	"weak_password":         {"weak_password", "Password requirements not met."},
	"db_connection_failed":  {"db_connection_failed", "Could not connect to database."},
	"user_already_exists":   {"user_already_exists", "User already exists."},
	"unauthorized":          {"unauthorized", "Unauthorized."},
	"user_not_found":        {"user_not_found", "User not found."},
	"internal_server_error": {"internal_server_error", "Internal server error."},
	"invalid_input":         {"invalid_input", "Invalid input."},
	"access_denied":         {"access_denied", "Access denied."},
	"invalid_credentials":   {"invalid_credentials", "Invalid credentials."},
	"email_not_verified":    {"email_not_verified", "Email not verified."},
	"invalid_otp":           {"invalid_otp", "Invalid or expired OTP."},
	"not_found":             {"not_found", "Resource not found."},
	"server_error":          {"server_error", "Internal server error."},
}

func LookupErrorDescription(key string) string {
	if code, ok := ErrorCodes[key]; ok {
		return code.Description
	}
	return key
}

// SendError writes a JSON error response to the http.ResponseWriter.
// Chi handlers don't return error — the caller uses `errorspkg.SendError(w, ...); return`.
func SendError(w http.ResponseWriter, status int, errorCode string, details ...string) {
	message := errorCode
	if len(details) > 0 {
		message = fmt.Sprintf("%s: %s", errorCode, strings.Join(details, ", "))
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(resppkg.ErrorResponse{Error: message})
}
