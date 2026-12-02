package auth

import (
	"crypto/rand"
	"fmt"
	"golang.org/x/crypto/bcrypt"
	"math/big"
	"sandbox/backend/config"
	"strings"
	"time"
)

// HashPassword hashes a password using bcrypt
func HashPassword(password string) (string, error) {
	bytes, err := bcrypt.GenerateFromPassword([]byte(password), 14)
	return string(bytes), err
}

// CheckPasswordHash compares a password with a hash
func CheckPasswordHash(password, hash string) bool {
	err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
	return err == nil
}

// ValidatePassword validates password strength
func ValidatePassword(password string) error {
	if len(password) < 8 {
		return fmt.Errorf("password must be at least 8 characters")
	}
	if !strings.ContainsAny(password, "ABCDEFGHIJKLMNOPQRSTUVWXYZ") {
		return fmt.Errorf("password must contain at least one uppercase letter")
	}
	if !strings.ContainsAny(password, "abcdefghijklmnopqrstuvwxyz") {
		return fmt.Errorf("password must contain at least one lowercase letter")
	}
	if !strings.ContainsAny(password, "0123456789") {
		return fmt.Errorf("password must contain at least one number")
	}
	if !strings.ContainsAny(password, "!@#$%^&*()_+-=[]{}|;:,.<>?") {
		return fmt.Errorf("password must contain at least one special character")
	}
	return nil
}

// OTP local fallback (used only when Redis is disabled)
var otpStore = make(map[string]OTPData)

type OTPData struct {
	Code      string
	ExpiresAt time.Time
}

// GenerateOTP generates a random OTP
func GenerateOTP() string {
	const otpLength = 6
	const digits = "0123456789"

	otp := make([]byte, otpLength)
	for i := range otp {
		num, _ := rand.Int(rand.Reader, big.NewInt(int64(len(digits))))
		otp[i] = digits[num.Int64()]
	}

	return string(otp)
}

// StoreOTP stores an OTP for an email
func StoreOTP(email, otp string) {
	expiry, _ := time.ParseDuration("10m")
	config.RedisCache.Set(config.Ctx, "otp:"+email, otp, expiry)
}

// VerifyOTP verifies an OTP for an email
func VerifyOTP(email, otp string) bool {
	storedOTP, err := config.RedisCache.Get(config.Ctx, "otp:"+email).Result()
	if err != nil || storedOTP != otp {
		return false
	}
	config.RedisCache.Del(config.Ctx, "otp:"+email)
	return true
}

func DeleteOTP(email string) bool {
	config.RedisCache.Del(config.Ctx, "otp:"+email)
	return true
}
