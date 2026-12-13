// Package config carrega a configuração a partir de variáveis de ambiente.
package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Env            string // development | test | production
	HTTPAddr       string
	DatabaseURL    string
	PublicBaseURL  string        // URL do frontend, ex.: https://petgps.com.br
	APIBaseURL     string        // URL pública da API (webhooks), ex.: https://petgps.com.br
	KeepAlive      time.Duration // KEEPALIVE_INTERVAL: a API se chama pela URL pública para o Render grátis não desligá-la; 0 desliga
	AllowedOrigins []string
	SecretKey      []byte // HMAC (tokens de leitura, hash de IP). >= 32 bytes
	SessionTTL     time.Duration
	CookieSecure   bool
	TrustProxy     bool

	// E-mail (SMTP transacional: Resend, SES, Postmark, etc.)
	SMTPHost     string
	SMTPPort     int
	SMTPUser     string
	SMTPPassword string
	MailFrom     string

	// WhatsApp Business Platform (Cloud API)
	WhatsAppToken         string
	WhatsAppPhoneNumberID string
	WhatsAppTemplateLang  string
	// Web Push (VAPID). Sem as chaves, a API gera um par e guarda em app_settings (cifrado).
	VAPIDPublicKey  string
	VAPIDPrivateKey string
	VAPIDSubscriber string

	// Mercado Pago
	MPAccessToken   string
	MPWebhookSecret string
	MPBaseURL       string

	// Armazenamento
	StorageDriver   string // local | s3
	StorageLocalDir string
	S3Endpoint      string
	S3Bucket        string
	S3AccessKey     string
	S3SecretKey     string
	S3PublicBaseURL string

	WorkerEnabled bool

	// Autocadastro de tutores pelo site. Desligado por padrão: a venda é feita pelo
	// administrador (venda direta) ou por um parceiro, que cadastram o tutor e enviam o convite.
	PublicSignup bool
}

func (c *Config) IsProd() bool { return c.Env == "production" }

func Load() (*Config, error) {
	c := &Config{
		Env:                   env("APP_ENV", "development"),
		HTTPAddr:              env("HTTP_ADDR", ":8080"),
		DatabaseURL:           env("DATABASE_URL", ""),
		PublicBaseURL:         strings.TrimRight(env("PUBLIC_BASE_URL", "http://localhost:5173"), "/"),
		APIBaseURL:            strings.TrimRight(env("API_BASE_URL", "http://localhost:8080"), "/"),
		SessionTTL:            envDuration("SESSION_TTL", 30*24*time.Hour),
		KeepAlive:             envDuration("KEEPALIVE_INTERVAL", 14*time.Minute),
		TrustProxy:            envBool("TRUST_PROXY", false),
		PublicSignup:          envBool("PUBLIC_SIGNUP", false),
		SMTPHost:              env("SMTP_HOST", ""),
		SMTPPort:              envInt("SMTP_PORT", 587),
		SMTPUser:              env("SMTP_USER", ""),
		SMTPPassword:          env("SMTP_PASSWORD", ""),
		MailFrom:              env("MAIL_FROM", "PETGPS <nao-responda@petgps.com.br>"),
		WhatsAppToken:         env("WHATSAPP_TOKEN", ""),
		WhatsAppPhoneNumberID: env("WHATSAPP_PHONE_NUMBER_ID", ""),
		WhatsAppTemplateLang:  env("WHATSAPP_TEMPLATE_LANG", "pt_BR"),
		VAPIDPublicKey:        env("VAPID_PUBLIC_KEY", ""),
		VAPIDPrivateKey:       env("VAPID_PRIVATE_KEY", ""),
		VAPIDSubscriber:       env("VAPID_SUBSCRIBER", "nao-responda@petgps.com.br"),
		MPAccessToken:         env("MP_ACCESS_TOKEN", ""),
		MPWebhookSecret:       env("MP_WEBHOOK_SECRET", ""),
		MPBaseURL:             strings.TrimRight(env("MP_BASE_URL", "https://api.mercadopago.com"), "/"),
		StorageDriver:         env("STORAGE_DRIVER", "local"),
		StorageLocalDir:       env("STORAGE_LOCAL_DIR", "./data/uploads"),
		S3Endpoint:            env("S3_ENDPOINT", ""),
		S3Bucket:              env("S3_BUCKET", ""),
		S3AccessKey:           env("S3_ACCESS_KEY", ""),
		S3SecretKey:           env("S3_SECRET_KEY", ""),
		S3PublicBaseURL:       strings.TrimRight(env("S3_PUBLIC_BASE_URL", ""), "/"),
		WorkerEnabled:         envBool("WORKER_ENABLED", true),
	}
	c.CookieSecure = envBool("COOKIE_SECURE", c.IsProd())
	for _, o := range strings.Split(env("ALLOWED_ORIGINS", c.PublicBaseURL), ",") {
		if o = strings.TrimSpace(o); o != "" {
			c.AllowedOrigins = append(c.AllowedOrigins, strings.TrimRight(o, "/"))
		}
	}
	c.SecretKey = []byte(env("SECRET_KEY", ""))

	var errs []string
	if c.DatabaseURL == "" {
		errs = append(errs, "DATABASE_URL é obrigatório")
	}
	if len(c.SecretKey) < 32 {
		if c.IsProd() {
			errs = append(errs, "SECRET_KEY precisa ter ao menos 32 caracteres")
		} else {
			c.SecretKey = []byte("dev-only-insecure-secret-key-change-me-0000")
		}
	}
	if c.IsProd() {
		if c.SMTPHost == "" {
			errs = append(errs, "SMTP_HOST é obrigatório em produção")
		}
		if c.MPAccessToken == "" || c.MPWebhookSecret == "" {
			errs = append(errs, "MP_ACCESS_TOKEN e MP_WEBHOOK_SECRET são obrigatórios em produção")
		}
		if !strings.HasPrefix(c.PublicBaseURL, "https://") {
			errs = append(errs, "PUBLIC_BASE_URL deve usar https em produção")
		}
		if c.StorageDriver == "local" && env("ALLOW_LOCAL_STORAGE", "") != "true" {
			errs = append(errs, "use STORAGE_DRIVER=s3 em produção (ou ALLOW_LOCAL_STORAGE=true com volume persistente)")
		}
	}
	if len(errs) > 0 {
		return nil, errors.New(strings.Join(errs, "; "))
	}
	return c, nil
}

func env(k, def string) string {
	if v, ok := os.LookupEnv(k); ok && v != "" {
		return v
	}
	return def
}

func envInt(k string, def int) int {
	if v := os.Getenv(k); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

func envBool(k string, def bool) bool {
	if v := os.Getenv(k); v != "" {
		b, err := strconv.ParseBool(v)
		if err == nil {
			return b
		}
	}
	return def
}

func envDuration(k string, def time.Duration) time.Duration {
	if v := os.Getenv(k); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			return d
		}
		panic(fmt.Sprintf("valor inválido para %s", k))
	}
	return def
}
