package security

import (
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

type AccessClaims struct {
	Role string `json:"role"`
	jwt.RegisteredClaims
}

type TokenIssuer interface {
	IssueAccessToken(userID, role string) (string, time.Time, error)
	ParseAccessToken(token string) (*AccessClaims, error)
}

type jwtIssuer struct {
	secret []byte
	issuer string
	ttl    time.Duration
}

func NewJWTIssuer(secret, issuer string, ttl time.Duration) (TokenIssuer, error) {
	if len(secret) < 32 {
		return nil, errors.New("JWT access secret must contain at least 32 bytes")
	}
	if issuer == "" || ttl <= 0 {
		return nil, errors.New("JWT issuer and positive access token TTL are required")
	}
	return &jwtIssuer{secret: []byte(secret), issuer: issuer, ttl: ttl}, nil
}

func (j *jwtIssuer) IssueAccessToken(userID, role string) (string, time.Time, error) {
	expiresAt := time.Now().UTC().Add(j.ttl)
	claims := AccessClaims{
		Role: role,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   userID,
			Issuer:    j.issuer,
			IssuedAt:  jwt.NewNumericDate(time.Now().UTC()),
			ExpiresAt: jwt.NewNumericDate(expiresAt),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString(j.secret)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("sign access token: %w", err)
	}
	return signed, expiresAt, nil
}

func (j *jwtIssuer) ParseAccessToken(tokenString string) (*AccessClaims, error) {
	claims := new(AccessClaims)
	token, err := jwt.ParseWithClaims(tokenString, claims, func(token *jwt.Token) (any, error) {
		if token.Method != jwt.SigningMethodHS256 {
			return nil, errors.New("unexpected JWT signing method")
		}
		return j.secret, nil
	}, jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}), jwt.WithIssuer(j.issuer))
	if err != nil {
		return nil, fmt.Errorf("parse access token: %w", err)
	}
	if !token.Valid || claims.Subject == "" || claims.Role == "" {
		return nil, errors.New("invalid access token claims")
	}
	return claims, nil
}
