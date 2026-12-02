package dto

// UserAuthInput is the request body for the user_auth token endpoint
type UserAuthInput struct {
	UserID      int64    `json:"user_id"`
	Email       string   `json:"email"`
	Role        string   `json:"role"`
	Balance     float64  `json:"balance"`
	Permissions []string `json:"permissions"`
}

// AdminTokenInput is the request body for the admin_token token endpoint
type AdminTokenInput struct {
	UserID      int64    `json:"user_id"`
	Role        string   `json:"role"`
	Permissions []string `json:"permissions"`
}

// MfaTokenInput is the request body for the mfa_token token endpoint
type MfaTokenInput struct {
	UserID int64  `json:"user_id"`
	Email  string `json:"email"`
}
