package account

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"strconv"
	"strings"
)

const (
	keyDerivationName      = "pbkdf2_sha256"
	passwordHashIterations = 600000
	passwordHashSeparator  = "$"
	passwordHashFieldCount = 4
	passwordSaltBytes      = 16
	passwordKeyBytes       = sha256.Size
)

var passwordHashEncoding = base64.RawStdEncoding

func HashPassword(password string) (string, error) {
	salt := make([]byte, passwordSaltBytes)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("password salt: %w", err)
	}
	key, err := pbkdf2.Key(sha256.New, password, salt, passwordHashIterations, passwordKeyBytes)
	if err != nil {
		return "", fmt.Errorf("hash password: %w", err)
	}
	return strings.Join([]string{
		keyDerivationName,
		strconv.Itoa(passwordHashIterations),
		passwordHashEncoding.EncodeToString(salt),
		passwordHashEncoding.EncodeToString(key),
	}, passwordHashSeparator), nil
}

func PasswordMatches(hash, password string) bool {
	fields := strings.Split(hash, passwordHashSeparator)
	if len(fields) != passwordHashFieldCount || fields[0] != keyDerivationName {
		return false
	}
	iterations, err := strconv.Atoi(fields[1])
	if err != nil || iterations < 1 {
		return false
	}
	salt, err := passwordHashEncoding.DecodeString(fields[2])
	if err != nil {
		return false
	}
	want, err := passwordHashEncoding.DecodeString(fields[3])
	if err != nil || len(want) == 0 {
		return false
	}
	got, err := pbkdf2.Key(sha256.New, password, salt, iterations, len(want))
	if err != nil {
		return false
	}
	return subtle.ConstantTimeCompare(got, want) == 1
}
