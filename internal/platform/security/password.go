package security

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"runtime"
	"strconv"
	"strings"

	"golang.org/x/crypto/argon2"
)

const (
	argonTime    uint32 = 3
	argonMemory  uint32 = 64 * 1024
	argonThreads uint8  = 2
	argonKeyLen  uint32 = 32
)

func HashPassword(password string) (string, error) {
	if len(password) < 6 {
		return "", errors.New("password must contain at least 6 characters")
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("generate salt: %w", err)
	}
	threads := argonThreads
	if runtime.NumCPU() == 1 {
		threads = 1
	}
	hash := argon2.IDKey([]byte(password), salt, argonTime, argonMemory, threads, argonKeyLen)
	return fmt.Sprintf("$argon2id$v=19$m=%d,t=%d,p=%d$%s$%s", argonMemory, argonTime, threads, base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(hash)), nil
}

func VerifyPassword(password, encoded string) (bool, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" || parts[2] != "v=19" {
		return false, errors.New("invalid password hash")
	}
	var memory, timeCost uint64
	var threads uint64
	var err error
	for _, setting := range strings.Split(parts[3], ",") {
		kv := strings.SplitN(setting, "=", 2)
		if len(kv) != 2 {
			return false, errors.New("invalid argon2 settings")
		}
		n, e := strconv.ParseUint(kv[1], 10, 32)
		if e != nil {
			return false, errors.New("invalid argon2 settings")
		}
		switch kv[0] {
		case "m":
			memory = n
		case "t":
			timeCost = n
		case "p":
			threads = n
		}
	}
	if memory == 0 || timeCost == 0 || threads == 0 || threads > 255 {
		return false, errors.New("invalid argon2 settings")
	}
	if memory > 256*1024 || timeCost > 10 || threads > 16 {
		return false, errors.New("argon2 settings exceed safety limits")
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return false, errors.New("invalid salt")
	}
	want, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(want) == 0 {
		return false, errors.New("invalid hash")
	}
	got := argon2.IDKey([]byte(password), salt, uint32(timeCost), uint32(memory), uint8(threads), uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}

// ValidUserPassword defines the policy for newly created or changed user passwords.
func ValidUserPassword(password string) bool {
	if len(password) < 6 || len(password) > 1024 {
		return false
	}
	for _, c := range password {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9') {
			return false
		}
	}
	return true
}
