// Package security reúne primitivas criptográficas: hash de senha, tokens opacos,
// códigos públicos de tag e assinaturas HMAC.
package security

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"strings"

	"golang.org/x/crypto/argon2"
)

// ---------------------------------------------------------------- Senhas (argon2id)

const (
	argonTime    = 2
	argonMemory  = 64 * 1024
	argonThreads = 2
	argonKeyLen  = 32
)

func HashPassword(pw string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key := argon2.IDKey([]byte(pw), salt, argonTime, argonMemory, argonThreads, argonKeyLen)
	return fmt.Sprintf("$argon2id$v=19$m=%d,t=%d,p=%d$%s$%s", argonMemory, argonTime, argonThreads,
		base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(key)), nil
}

func VerifyPassword(pw, encoded string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false
	}
	var m uint32
	var t uint32
	var p uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &m, &t, &p); err != nil {
		return false
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return false
	}
	want, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil {
		return false
	}
	got := argon2.IDKey([]byte(pw), salt, t, m, p, uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1
}

var ErrWeakPassword = errors.New("a senha deve ter ao menos 10 caracteres, com letras e números")

func ValidatePassword(pw string) error {
	if len(pw) < 10 || len(pw) > 200 {
		return ErrWeakPassword
	}
	var letter, digit bool
	for _, r := range pw {
		switch {
		case r >= '0' && r <= '9':
			digit = true
		case (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || r > 127:
			letter = true
		}
	}
	if !letter || !digit {
		return ErrWeakPassword
	}
	return nil
}

// ---------------------------------------------------------------- Tokens opacos

// NewToken retorna um token aleatório (256 bits) e seu hash SHA-256 (o que vai para o banco).
func NewToken() (string, []byte) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	tok := base64.RawURLEncoding.EncodeToString(b)
	return tok, HashToken(tok)
}

func HashToken(tok string) []byte {
	h := sha256.Sum256([]byte(tok))
	return h[:]
}

// ---------------------------------------------------------------- Códigos públicos de tag

// Alfabeto sem caracteres ambíguos (0/o, 1/l/i) — 32 símbolos = 5 bits por caractere.
const codeAlphabet = "23456789abcdefghjkmnpqrstuvwxyz0"

// 8 dígitos + 23 letras + "0" = 32 símbolos (sem 1, i, l, o).

// NewPublicCode gera 10 caracteres (≈50 bits de entropia) com crypto/rand.
func NewPublicCode() string {
	var sb strings.Builder
	max := big.NewInt(int64(len(codeAlphabet)))
	for i := 0; i < 10; i++ {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			panic(err)
		}
		sb.WriteByte(codeAlphabet[n.Int64()])
	}
	return sb.String()
}

// NormalizePublicCode aceita "abcde-fghjk", maiúsculas e espaços; retorna "" se inválido.
func NormalizePublicCode(in string) string {
	s := strings.ToLower(strings.TrimSpace(in))
	s = strings.ReplaceAll(s, "-", "")
	if len(s) != 10 {
		return ""
	}
	for _, r := range s {
		if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'z')) {
			return ""
		}
	}
	return s
}

// FormatPublicCode exibe o código como "abcde-fghjk".
func FormatPublicCode(code string) string {
	if len(code) != 10 {
		return code
	}
	return code[:5] + "-" + code[5:]
}

// NewPIN gera um PIN numérico de ativação (impresso na embalagem).
func NewPIN() string {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		panic(err)
	}
	return fmt.Sprintf("%06d", n.Int64())
}

// ---------------------------------------------------------------- HMAC

type Signer struct{ key []byte }

func NewSigner(key []byte) *Signer { return &Signer{key: key} }

func (s *Signer) Sign(parts ...string) string {
	m := hmac.New(sha256.New, s.key)
	m.Write([]byte(strings.Join(parts, "|")))
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

func (s *Signer) Verify(sig string, parts ...string) bool {
	return hmac.Equal([]byte(sig), []byte(s.Sign(parts...)))
}

// HashIP pseudonimiza o IP (LGPD): permite rate-limit/antifraude sem guardar o IP em claro.
func (s *Signer) HashIP(ip string) string {
	m := hmac.New(sha256.New, s.key)
	m.Write([]byte("ip|" + ip))
	return hex.EncodeToString(m.Sum(nil))[:32]
}

// ---------------------------------------------------------------- Cifra simétrica (PIN de ativação)

// SealPIN cifra o PIN com AES-256-GCM (chave derivada do SECRET_KEY). O PIN precisa ser
// recuperável para impressão de etiquetas, por isso é cifrado e não apenas hasheado.
func (s *Signer) SealPIN(pin string) (string, error) {
	gcm, err := s.gcm()
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	return "g1:" + base64.RawURLEncoding.EncodeToString(gcm.Seal(nonce, nonce, []byte(pin), nil)), nil
}

func (s *Signer) OpenPIN(enc string) (string, error) {
	if !strings.HasPrefix(enc, "g1:") {
		return "", errors.New("formato de PIN desconhecido")
	}
	raw, err := base64.RawURLEncoding.DecodeString(enc[3:])
	if err != nil {
		return "", err
	}
	gcm, err := s.gcm()
	if err != nil {
		return "", err
	}
	if len(raw) < gcm.NonceSize() {
		return "", errors.New("PIN corrompido")
	}
	out, err := gcm.Open(nil, raw[:gcm.NonceSize()], raw[gcm.NonceSize():], nil)
	return string(out), err
}

func (s *Signer) CheckPIN(enc, pin string) bool {
	want, err := s.OpenPIN(enc)
	return err == nil && len(pin) == len(want) && subtle.ConstantTimeCompare([]byte(want), []byte(pin)) == 1
}

func (s *Signer) gcm() (cipher.AEAD, error) {
	k := sha256.Sum256(append([]byte("pin-key|"), s.key...))
	block, err := aes.NewCipher(k[:])
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}
