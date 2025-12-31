package auth

import (
	"errors"
	"strconv"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

func HashPassword(password string) (string, error) {
	hashedPasswordBytes, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(hashedPasswordBytes), nil
}

func CheckPassword(passwordHash string, password string) bool {
	return bcrypt.CompareHashAndPassword([]byte(passwordHash), []byte(password)) == nil
}

type UserTokenClaims struct {
	UserLogin string `json:"login"`
	jwt.RegisteredClaims
}

func IssueUserJWTToken(
	jwtSigningSecret []byte,
	userID int64,
	userLogin string,
	tokenTimeToLive time.Duration,
) (string, error) {

	currentTime := time.Now()

	userClaims := UserTokenClaims{
		UserLogin: userLogin,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   strconv.FormatInt(userID, 10),
			IssuedAt:  jwt.NewNumericDate(currentTime),
			ExpiresAt: jwt.NewNumericDate(currentTime.Add(tokenTimeToLive)),
		},
	}

	jwtToken := jwt.NewWithClaims(jwt.SigningMethodHS256, userClaims)

	signedTokenString, err := jwtToken.SignedString(jwtSigningSecret)
	if err != nil {
		return "", err
	}

	return signedTokenString, nil
}

func ParseUserJWTToken(
	jwtSigningSecret []byte,
	tokenString string,
) (*UserTokenClaims, error) {

	parsedToken, err := jwt.ParseWithClaims(
		tokenString,
		&UserTokenClaims{},
		func(token *jwt.Token) (any, error) {
			if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
				return nil, errors.New("unexpected JWT signing method")
			}
			return jwtSigningSecret, nil
		},
	)
	if err != nil {
		return nil, err
	}

	userClaims, ok := parsedToken.Claims.(*UserTokenClaims)
	if !ok || !parsedToken.Valid {
		return nil, errors.New("invalid JWT token")
	}

	return userClaims, nil
}
