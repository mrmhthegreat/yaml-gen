package response

// TokenResponse is returned after successfully generating a JWT token
type TokenResponse struct {
	Token     string `json:"token"`
	Algorithm string `json:"algorithm"`
	ExpiresIn int    `json:"expires_in"`
	TokenType string `json:"token_type"`
}

// AuthUserResponse is the standard authentication response
type AuthUserResponse struct {
	Token        string `json:"token"`
	RefreshToken string `json:"refresh_token,omitempty"`
	Verified     bool   `json:"verified"`
}
