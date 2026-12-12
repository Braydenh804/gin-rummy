package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"strconv"
	"strings"

	"golang.org/x/crypto/argon2"
)

const (
	argonTime    uint32 = 1
	argonMemory  uint32 = 64 * 1024
	argonThreads uint8  = 1
	argonSaltLen        = 16
	argonKeyLen  uint32 = 32
)

func hashPassword(password string) (string, error) {
	salt := make([]byte, argonSaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key := argon2.IDKey([]byte(password), salt, argonTime, argonMemory, argonThreads, argonKeyLen)
	encoded := fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version,
		argonMemory,
		argonTime,
		argonThreads,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(key),
	)
	return encoded, nil
}

func verifyPassword(password, encoded string) error {
	salt, key, err := decodePHC(encoded)
	if err != nil {
		return errAuthFailed
	}
	derived := argon2.IDKey([]byte(password), salt, argonTime, argonMemory, argonThreads, argonKeyLen)
	if subtle.ConstantTimeCompare(derived, key) != 1 {
		return errAuthFailed
	}
	return nil
}

func decodePHC(encoded string) (salt, key []byte, err error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" {
		return nil, nil, errAuthFailed
	}
	version, err := namedUint(parts[2], "v")
	if err != nil || version != uint32(argon2.Version) {
		return nil, nil, errAuthFailed
	}
	params := strings.Split(parts[3], ",")
	if len(params) != 3 {
		return nil, nil, errAuthFailed
	}
	memory, err := namedUint(params[0], "m")
	if err != nil || memory != argonMemory {
		return nil, nil, errAuthFailed
	}
	timeCost, err := namedUint(params[1], "t")
	if err != nil || timeCost != argonTime {
		return nil, nil, errAuthFailed
	}
	threads, err := namedUint(params[2], "p")
	if err != nil || threads != uint32(argonThreads) {
		return nil, nil, errAuthFailed
	}
	salt, err = base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil || len(salt) != argonSaltLen {
		return nil, nil, errAuthFailed
	}
	key, err = base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(key) != int(argonKeyLen) {
		return nil, nil, errAuthFailed
	}
	return salt, key, nil
}

func namedUint(field, name string) (uint32, error) {
	key, value, ok := strings.Cut(field, "=")
	if !ok || key != name || value == "" {
		return 0, errAuthFailed
	}
	n, err := strconv.ParseUint(value, 10, 32)
	if err != nil {
		return 0, errAuthFailed
	}
	return uint32(n), nil
}
