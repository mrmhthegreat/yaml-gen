package jwt

import (
	"errors"
	"strings"
	"time"

	exjwtpkg "github.com/golang-jwt/jwt/v5"
	"github.com/spf13/viper"
)

// TokenPayload defines the data embedded in the JWT
type TokenPayload struct {
	UserID    string  `json:"user_id"`
	Email     string  `json:"email,omitempty"`
	Role      string  `json:"role,omitempty"`
	Verified  bool    `json:"verified,omitempty"`
	Fullname  string  `json:"fullname"`
	Avatar    string  `json:"avatar"`
	Bio       *string `json:"bio"`
	PostCount int     `json:"post_count"`
}

// GenerateJWT generates a JWT token for a user with dynamic configuration
func GenerateJWT(payload TokenPayload) (string, error) {
	claims := exjwtpkg.MapClaims{
		"user_id":    payload.UserID,
		"email":      payload.Email,
		"role":       payload.Role,
		"verified":   payload.Verified,
		"fullname":   payload.Fullname,
		"avatar":     payload.Avatar,
		"bio":        payload.Bio,
		"post_count": payload.PostCount,
		"exp":        time.Now().Add(time.Hour * 24).Unix(),
		"iat":        time.Now().Unix(),
	}

	var token *exjwtpkg.Token
	token = exjwtpkg.NewWithClaims(exjwtpkg.SigningMethodHS256, claims)
	return token.SignedString([]byte(viper.GetString("JWT_SECRET")))
}

// GenerateRefreshJWT generates a refresh JWT token with dynamic configuration
func GenerateRefreshJWT(payload TokenPayload) (string, error) {
	expiry, _ := time.ParseDuration("168h")

	claims := exjwtpkg.MapClaims{
		"user_id":    payload.UserID,
		"email":      payload.Email,
		"role":       payload.Role,
		"verified":   payload.Verified,
		"fullname":   payload.Fullname,
		"avatar":     payload.Avatar,
		"bio":        payload.Bio,
		"post_count": payload.PostCount,
		"exp":        time.Now().Add(expiry).Unix(),
		"iat":        time.Now().Unix(),
		"type":       "refresh",
	}

	var token *exjwtpkg.Token
	token = exjwtpkg.NewWithClaims(exjwtpkg.SigningMethodHS256, claims)
	return token.SignedString([]byte(viper.GetString("JWT_SECRET")))
}

// ValidateToken validates an access token and returns the parsed payload.
// It strips the "Bearer " prefix if present.
func ValidateToken(authHeader string) (*TokenPayload, error) {
	tokenString := strings.TrimPrefix(authHeader, "Bearer ")

	token, err := exjwtpkg.Parse(tokenString, func(token *exjwtpkg.Token) (interface{}, error) {
		if _, ok := token.Method.(*exjwtpkg.SigningMethodHMAC); !ok || token.Method.Alg() != "HS256" {
			return nil, errors.New("unexpected signing method")
		}
		return []byte(viper.GetString("JWT_SECRET")), nil
	})
	if err != nil {
		return nil, err
	}
	if !token.Valid {
		return nil, errors.New("invalid token")
	}
	mapClaims, ok := token.Claims.(exjwtpkg.MapClaims)
	if !ok {
		return nil, errors.New("invalid claims format")
	}

	// Build TokenPayload from claims
	payload := &TokenPayload{}

	// user_id (required)
	if v, ok := mapClaims["user_id"]; ok {
		if f, ok := v.(string); ok {
			payload.UserID = string(f)
		}
	} else {
		return nil, errors.New("missing user_id claim")
	}
	// email
	if v, ok := mapClaims["email"]; ok {
		if s, ok := v.(string); ok {
			payload.Email = s
		}
	}
	// role
	if v, ok := mapClaims["role"]; ok {
		if s, ok := v.(string); ok {
			payload.Role = s
		}
	}
	// verified
	if v, ok := mapClaims["verified"]; ok {
		if b, ok := v.(bool); ok {
			payload.Verified = b
		}
	}

	// Dynamic claims from config
	if v, ok := mapClaims["fullname"]; ok {
		if s, ok := v.(string); ok {
			payload.Fullname = s
		}
	}
	if v, ok := mapClaims["avatar"]; ok {
		if s, ok := v.(string); ok {
			payload.Avatar = s
		}
	}
	if v, ok := mapClaims["bio"]; ok {
		if s, ok := v.(string); ok {
			payload.Bio = &s
		}
	}
	if v, ok := mapClaims["post_count"]; ok {
		if f, ok := v.(float64); ok {
			payload.PostCount = int(f)
		}
	}

	return payload, nil
}

// ValidateRefreshToken validates a refresh token and returns claims
func ValidateRefreshToken(authHeader string) (exjwtpkg.MapClaims, error) {
	tokenString := strings.TrimPrefix(authHeader, "Bearer ")

	token, err := exjwtpkg.Parse(tokenString, func(token *exjwtpkg.Token) (interface{}, error) {
		if _, ok := token.Method.(*exjwtpkg.SigningMethodHMAC); !ok || token.Method.Alg() != "HS256" {
			return nil, errors.New("unexpected signing method")
		}
		return []byte(viper.GetString("JWT_SECRET")), nil
	})
	if err != nil {
		return nil, err
	}
	if claims, ok := token.Claims.(exjwtpkg.MapClaims); ok && token.Valid {
		if refreshType, ok := claims["type"].(string); !ok || refreshType != "refresh" {
			return nil, errors.New("invalid token type")
		}
		return claims, nil
	}
	return nil, errors.New("invalid token")
}

// ============================================
// NAMED TOKEN PAYLOADS & VALIDATORS
// ============================================

// User_authTokenPayload is the typed payload for user_auth
type User_authTokenPayload struct {
	UserID      int64    `json:"user_id"`
	Email       string   `json:"email"`
	Role        string   `json:"role"`
	Balance     float64  `json:"balance"`
	Permissions []string `json:"permissions"`
	AppID       string   `json:"app_id"`
	RequestIp   string   `json:"request_ip"`
}

// GenerateUser_authToken generates a user_auth JWT
func GenerateUser_authToken(claims exjwtpkg.MapClaims) (string, error) {
	claims["exp"] = time.Now().Add(time.Hour * 24).Unix()
	claims["iat"] = time.Now().Unix()
	claims["token_type"] = "user_auth"

	var token *exjwtpkg.Token
	token = exjwtpkg.NewWithClaims(exjwtpkg.SigningMethodHS256, claims)
	return token.SignedString([]byte(viper.GetString("JWT_SECRET")))
}

// ValidateUser_authToken validates a user_auth token and returns typed payload
func ValidateUser_authToken(authHeader string) (*User_authTokenPayload, error) {
	tokenString := strings.TrimPrefix(authHeader, "Bearer ")

	token, err := exjwtpkg.Parse(tokenString, func(token *exjwtpkg.Token) (interface{}, error) {
		if _, ok := token.Method.(*exjwtpkg.SigningMethodHMAC); !ok || token.Method.Alg() != "HS256" {
			return nil, errors.New("unexpected signing method")
		}
		return []byte(viper.GetString("JWT_SECRET")), nil
	})
	if err != nil {
		return nil, err
	}
	if !token.Valid {
		return nil, errors.New("invalid token")
	}
	mapClaims, ok := token.Claims.(exjwtpkg.MapClaims)
	if !ok {
		return nil, errors.New("invalid claims")
	}

	payload := &User_authTokenPayload{}
	// user_id
	if v, ok := mapClaims["user_id"]; ok {
		if f, ok := v.(float64); ok {
			payload.UserID = int64(f)
		}
	} else {
		return nil, errors.New("missing required claim: user_id")
	}
	// email
	if v, ok := mapClaims["email"]; ok {
		if s, ok := v.(string); ok {
			payload.Email = s
		}
	} else {
		return nil, errors.New("missing required claim: email")
	}
	// role
	if v, ok := mapClaims["role"]; ok {
		if s, ok := v.(string); ok {
			payload.Role = s
		}
	}
	// balance
	if v, ok := mapClaims["balance"]; ok {
		if f, ok := v.(float64); ok {
			payload.Balance = f
		}
	}
	// permissions
	if v, ok := mapClaims["permissions"]; ok {
		if arr, ok := v.([]interface{}); ok {
			for _, item := range arr {
				if s, ok := item.(string); ok {
					payload.Permissions = append(payload.Permissions, s)
				}
			}
		}
	}
	// app_id
	if v, ok := mapClaims["app_id"]; ok {
		if s, ok := v.(string); ok {
			payload.AppID = s
		}
		if payload.AppID != viper.GetString("APP_ID") {
			return nil, errors.New("claim app_id does not match config")
		}
	} else {
		return nil, errors.New("missing required claim: app_id")
	}
	// request_ip
	if v, ok := mapClaims["request_ip"]; ok {
		if s, ok := v.(string); ok {
			payload.RequestIp = s
		}
	}

	return payload, nil
}

// Admin_tokenTokenPayload is the typed payload for admin_token
type Admin_tokenTokenPayload struct {
	UserID      int64    `json:"user_id"`
	Role        string   `json:"role"`
	Permissions []string `json:"permissions"`
}

// GenerateAdmin_tokenToken generates a admin_token JWT
func GenerateAdmin_tokenToken(claims exjwtpkg.MapClaims) (string, error) {
	claims["exp"] = time.Now().Add(time.Hour * 720).Unix()
	claims["iat"] = time.Now().Unix()
	claims["token_type"] = "admin_token"

	var token *exjwtpkg.Token
	token = exjwtpkg.NewWithClaims(exjwtpkg.SigningMethodHS512, claims)
	return token.SignedString([]byte(viper.GetString("ADMIN_TOKEN_SECRET")))
}

// ValidateAdmin_tokenToken validates a admin_token token and returns typed payload
func ValidateAdmin_tokenToken(authHeader string) (*Admin_tokenTokenPayload, error) {
	tokenString := strings.TrimPrefix(authHeader, "Bearer ")

	token, err := exjwtpkg.Parse(tokenString, func(token *exjwtpkg.Token) (interface{}, error) {
		if _, ok := token.Method.(*exjwtpkg.SigningMethodHMAC); !ok || token.Method.Alg() != "HS512" {
			return nil, errors.New("unexpected signing method")
		}
		return []byte(viper.GetString("ADMIN_TOKEN_SECRET")), nil
	})
	if err != nil {
		return nil, err
	}
	if !token.Valid {
		return nil, errors.New("invalid token")
	}
	mapClaims, ok := token.Claims.(exjwtpkg.MapClaims)
	if !ok {
		return nil, errors.New("invalid claims")
	}

	payload := &Admin_tokenTokenPayload{}
	// user_id
	if v, ok := mapClaims["user_id"]; ok {
		if f, ok := v.(float64); ok {
			payload.UserID = int64(f)
		}
	} else {
		return nil, errors.New("missing required claim: user_id")
	}
	// role
	if v, ok := mapClaims["role"]; ok {
		if s, ok := v.(string); ok {
			payload.Role = s
		}
	} else {
		return nil, errors.New("missing required claim: role")
	}
	// permissions
	if v, ok := mapClaims["permissions"]; ok {
		if arr, ok := v.([]interface{}); ok {
			for _, item := range arr {
				if s, ok := item.(string); ok {
					payload.Permissions = append(payload.Permissions, s)
				}
			}
		}
	}

	return payload, nil
}

// Secure_apiTokenPayload is the typed payload for secure_api
type Secure_apiTokenPayload struct {
	UserID    int64  `json:"user_id"`
	Tier      string `json:"tier"`
	IsPremium bool   `json:"is_premium"`
}

// GenerateSecure_apiToken generates a secure_api JWT
func GenerateSecure_apiToken(claims exjwtpkg.MapClaims) (string, error) {
	claims["exp"] = time.Now().Add(time.Hour * 24).Unix()
	claims["iat"] = time.Now().Unix()
	claims["token_type"] = "secure_api"

	var token *exjwtpkg.Token
	token = exjwtpkg.NewWithClaims(exjwtpkg.SigningMethodHS512, claims)
	return token.SignedString([]byte(viper.GetString("JWT_SECRET_SECURE")))
}

// ValidateSecure_apiToken validates a secure_api token and returns typed payload
func ValidateSecure_apiToken(authHeader string) (*Secure_apiTokenPayload, error) {
	tokenString := strings.TrimPrefix(authHeader, "Token ")

	token, err := exjwtpkg.Parse(tokenString, func(token *exjwtpkg.Token) (interface{}, error) {
		if _, ok := token.Method.(*exjwtpkg.SigningMethodHMAC); !ok || token.Method.Alg() != "HS512" {
			return nil, errors.New("unexpected signing method")
		}
		return []byte(viper.GetString("JWT_SECRET_SECURE")), nil
	})
	if err != nil {
		return nil, err
	}
	if !token.Valid {
		return nil, errors.New("invalid token")
	}
	mapClaims, ok := token.Claims.(exjwtpkg.MapClaims)
	if !ok {
		return nil, errors.New("invalid claims")
	}

	payload := &Secure_apiTokenPayload{}
	// user_id
	if v, ok := mapClaims["user_id"]; ok {
		if f, ok := v.(float64); ok {
			payload.UserID = int64(f)
		}
	} else {
		return nil, errors.New("missing required claim: user_id")
	}
	// tier
	if v, ok := mapClaims["tier"]; ok {
		if s, ok := v.(string); ok {
			payload.Tier = s
		}
	} else {
		return nil, errors.New("missing required claim: tier")
	}
	// is_premium
	if v, ok := mapClaims["is_premium"]; ok {
		if b, ok := v.(bool); ok {
			payload.IsPremium = b
		}
	}

	return payload, nil
}

// Flexible_jwtTokenPayload is the typed payload for flexible_jwt
type Flexible_jwtTokenPayload struct {
}

// GenerateFlexible_jwtToken generates a flexible_jwt JWT
func GenerateFlexible_jwtToken(claims exjwtpkg.MapClaims) (string, error) {
	claims["exp"] = time.Now().Add(time.Hour * 24).Unix()
	claims["iat"] = time.Now().Unix()
	claims["token_type"] = "flexible_jwt"

	var token *exjwtpkg.Token
	token = exjwtpkg.NewWithClaims(exjwtpkg.SigningMethodHS256, claims)
	return token.SignedString([]byte(viper.GetString("JWT_SECRET")))
}

// ValidateFlexible_jwtToken validates a flexible_jwt token and returns typed payload
func ValidateFlexible_jwtToken(authHeader string) (*Flexible_jwtTokenPayload, error) {
	tokenString := strings.TrimPrefix(authHeader, "Bearer ")

	token, err := exjwtpkg.Parse(tokenString, func(token *exjwtpkg.Token) (interface{}, error) {
		if _, ok := token.Method.(*exjwtpkg.SigningMethodHMAC); !ok || token.Method.Alg() != "HS256" {
			return nil, errors.New("unexpected signing method")
		}
		return []byte(viper.GetString("JWT_SECRET")), nil
	})
	if err != nil {
		return nil, err
	}
	if !token.Valid {
		return nil, errors.New("invalid token")
	}
	mapClaims, ok := token.Claims.(exjwtpkg.MapClaims)
	if !ok {
		return nil, errors.New("invalid claims")
	}

	payload := &Flexible_jwtTokenPayload{}
	_ = mapClaims

	return payload, nil
}

// Device_tokenTokenPayload is the typed payload for device_token
type Device_tokenTokenPayload struct {
	DeviceID    string `json:"device_id"`
	Fingerprint string `json:"fingerprint"`
}

// GenerateDevice_tokenToken generates a device_token JWT
func GenerateDevice_tokenToken(claims exjwtpkg.MapClaims) (string, error) {
	claims["exp"] = time.Now().Add(time.Hour * 24).Unix()
	claims["iat"] = time.Now().Unix()
	claims["token_type"] = "device_token"

	var token *exjwtpkg.Token
	token = exjwtpkg.NewWithClaims(exjwtpkg.SigningMethodHS256, claims)
	return token.SignedString([]byte(viper.GetString("DEVICE_SECRET")))
}

// ValidateDevice_tokenToken validates a device_token token and returns typed payload
func ValidateDevice_tokenToken(authHeader string) (*Device_tokenTokenPayload, error) {
	tokenString := strings.TrimPrefix(authHeader, "Bearer ")

	token, err := exjwtpkg.Parse(tokenString, func(token *exjwtpkg.Token) (interface{}, error) {
		if _, ok := token.Method.(*exjwtpkg.SigningMethodHMAC); !ok || token.Method.Alg() != "HS256" {
			return nil, errors.New("unexpected signing method")
		}
		return []byte(viper.GetString("DEVICE_SECRET")), nil
	})
	if err != nil {
		return nil, err
	}
	if !token.Valid {
		return nil, errors.New("invalid token")
	}
	mapClaims, ok := token.Claims.(exjwtpkg.MapClaims)
	if !ok {
		return nil, errors.New("invalid claims")
	}

	payload := &Device_tokenTokenPayload{}
	// device_id
	if v, ok := mapClaims["device_id"]; ok {
		if s, ok := v.(string); ok {
			payload.DeviceID = s
		}
	} else {
		return nil, errors.New("missing required claim: device_id")
	}
	// fingerprint
	if v, ok := mapClaims["fingerprint"]; ok {
		if s, ok := v.(string); ok {
			payload.Fingerprint = s
		}
	}

	return payload, nil
}

// Mfa_tokenTokenPayload is the typed payload for mfa_token
type Mfa_tokenTokenPayload struct {
	UserID int64  `json:"user_id"`
	Email  string `json:"email"`
}

// GenerateMfa_tokenToken generates a mfa_token JWT
func GenerateMfa_tokenToken(claims exjwtpkg.MapClaims) (string, error) {
	claims["exp"] = time.Now().Add(time.Hour * 1).Unix()
	claims["iat"] = time.Now().Unix()
	claims["token_type"] = "mfa_token"

	var token *exjwtpkg.Token
	token = exjwtpkg.NewWithClaims(exjwtpkg.SigningMethodHS512, claims)
	return token.SignedString([]byte(viper.GetString("JWT_SECRET")))
}

// ValidateMfa_tokenToken validates a mfa_token token and returns typed payload
func ValidateMfa_tokenToken(authHeader string) (*Mfa_tokenTokenPayload, error) {
	tokenString := strings.TrimPrefix(authHeader, "Bearer ")

	token, err := exjwtpkg.Parse(tokenString, func(token *exjwtpkg.Token) (interface{}, error) {
		if _, ok := token.Method.(*exjwtpkg.SigningMethodHMAC); !ok || token.Method.Alg() != "HS512" {
			return nil, errors.New("unexpected signing method")
		}
		return []byte(viper.GetString("JWT_SECRET")), nil
	})
	if err != nil {
		return nil, err
	}
	if !token.Valid {
		return nil, errors.New("invalid token")
	}
	mapClaims, ok := token.Claims.(exjwtpkg.MapClaims)
	if !ok {
		return nil, errors.New("invalid claims")
	}

	payload := &Mfa_tokenTokenPayload{}
	// user_id
	if v, ok := mapClaims["user_id"]; ok {
		if f, ok := v.(float64); ok {
			payload.UserID = int64(f)
		}
	} else {
		return nil, errors.New("missing required claim: user_id")
	}
	// email
	if v, ok := mapClaims["email"]; ok {
		if s, ok := v.(string); ok {
			payload.Email = s
		}
	} else {
		return nil, errors.New("missing required claim: email")
	}

	return payload, nil
}
