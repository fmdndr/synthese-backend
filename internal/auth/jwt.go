// File: internal/auth/jwt.go
package auth

import (
	"errors"
	"fmt"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

// ErrInvalidToken is returned for any JWT failure (expired, bad signature, …).
var ErrInvalidToken = errors.New("invalid token")

// Validator parses and validates HS256 JWTs and returns the "sub" UUID.
type Validator struct {
	secret []byte
}

// NewValidator returns a Validator or an error if the secret is empty.
func NewValidator(secret string) (*Validator, error) {
	if secret == "" {
		return nil, errors.New("JWT_SECRET is not set")
	}
	return &Validator{secret: []byte(secret)}, nil
}

// UserID validates the raw token string and extracts sub as a UUID.
func (v *Validator) UserID(raw string) (uuid.UUID, error) {
	tok, err := jwt.Parse(raw, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", t.Header["alg"])
		}
		return v.secret, nil
	}, jwt.WithValidMethods([]string{"HS256"}))
	if err != nil || !tok.Valid {
		return uuid.Nil, ErrInvalidToken
	}
	claims, ok := tok.Claims.(jwt.MapClaims)
	if !ok {
		return uuid.Nil, ErrInvalidToken
	}
	sub, _ := claims["sub"].(string)
	id, err := uuid.Parse(sub)
	if err != nil {
		return uuid.Nil, ErrInvalidToken
	}
	return id, nil
}

