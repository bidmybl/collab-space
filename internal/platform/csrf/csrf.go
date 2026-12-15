package csrf

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"strconv"
	"strings"
)

const randomBytes = 32

type Manager struct {
	secret []byte
}

func NewManager(secret string) (*Manager, error) {
	if len(secret) < randomBytes {
		return nil, errors.New("CSRF secret must contain at least 32 bytes")
	}
	return &Manager{secret: []byte(secret)}, nil
}

func (m *Manager) NewContext() (string, error) {
	value := make([]byte, randomBytes)
	if _, err := rand.Read(value); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(value), nil
}

func (m *Manager) Generate(contextID string) (string, error) {
	if !validContext(contextID) {
		return "", errors.New("invalid CSRF context")
	}
	nonce := make([]byte, randomBytes)
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}

	encodedNonce := base64.RawURLEncoding.EncodeToString(nonce)
	encodedMAC := base64.RawURLEncoding.EncodeToString(m.sign(contextID, encodedNonce))
	return encodedNonce + "." + encodedMAC, nil
}

func (m *Manager) Validate(token, contextID string) bool {
	if !validContext(contextID) {
		return false
	}
	parts := splitToken(token)
	if len(parts) != 2 {
		return false
	}
	nonce, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil || len(nonce) != randomBytes {
		return false
	}
	providedMAC, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil || len(providedMAC) != sha256.Size {
		return false
	}
	return hmac.Equal(providedMAC, m.sign(contextID, parts[0]))
}

func (m *Manager) sign(contextID, nonce string) []byte {
	mac := hmac.New(sha256.New, m.secret)
	_, _ = mac.Write([]byte("collab-space-csrf-v1\x00"))
	_, _ = mac.Write([]byte(strconv.Itoa(len(contextID))))
	_, _ = mac.Write([]byte{':'})
	_, _ = mac.Write([]byte(contextID))
	_, _ = mac.Write([]byte(nonce))
	return mac.Sum(nil)
}

func validContext(value string) bool {
	decoded, err := base64.RawURLEncoding.DecodeString(value)
	return err == nil && len(decoded) == randomBytes
}

func splitToken(token string) []string {
	parts := strings.Split(token, ".")
	if len(parts) == 2 && len(parts[0]) == 43 && len(parts[1]) == 43 {
		return parts
	}
	return nil
}
