// Package config reads and checks environment variables.
package config

import (
	"errors"
	"fmt"
	"os"
	"strings"
)

// Config is the whole runtime configuration.
type Config struct {
	AppEnv              string
	AppBaseURL          string
	WebBaseURL          string // public frontend URL used in email links
	Port                string
	DatabaseURL         string
	JWTSecret           string
	RefreshSalt         string
	KYCProvider         string // "dojah" or "fake"
	CORSOrigins         []string
	AdminSeedEmail      string
	AdminSeedPass       string
	SandboxToolsEnabled bool
	DVAProvider         string // "paystack" or "monnify" for salary accounts

	Dojah    Dojah
	Paystack Paystack
	Monnify  Monnify
	Email    Email
}

type Dojah struct {
	AppID         string
	SecretKey     string
	PublicKey     string
	WidgetID      string
	BaseURL       string
	WebhookSecret string
}

type Paystack struct {
	SecretKey          string
	PublicKey          string
	BaseURL            string
	PreferredBank      string
	WebhookSecret      string
	AllowLiveTransfers bool
}

type Monnify struct {
	APIKey       string
	SecretKey    string
	ContractCode string
	BaseURL      string
}

// Configured reports whether Monnify has the credentials needed to provision
// reserved accounts.
func (m Monnify) Configured() bool {
	return m.APIKey != "" && m.SecretKey != "" && m.ContractCode != "" && m.BaseURL != ""
}

type Email struct {
	APIToken string
	From     string
	FromName string
}

// Load reads the environment. A missing database is allowed so the service can
// boot and report its state; money endpoints return 503 until it is set.
func Load() (Config, error) {
	appEnv := env("APP_ENV", "development")
	defaultWebBase := "http://localhost:3000"
	if appEnv == "production" {
		defaultWebBase = "https://paysplit.koder.sbs"
	}
	c := Config{
		AppEnv:              appEnv,
		AppBaseURL:          strings.TrimRight(env("APP_BASE_URL", "http://localhost:8080"), "/"),
		WebBaseURL:          strings.TrimRight(env("WEB_BASE_URL", defaultWebBase), "/"),
		Port:                env("PORT", "8080"),
		DatabaseURL:         strings.TrimSpace(os.Getenv("DATABASE_URL")),
		JWTSecret:           os.Getenv("JWT_SECRET"),
		RefreshSalt:         os.Getenv("REFRESH_TOKEN_PEPPER"),
		KYCProvider:         strings.ToLower(env("KYC_PROVIDER", "dojah")),
		CORSOrigins:         splitList(env("CORS_ORIGINS", "http://localhost:3000")),
		AdminSeedEmail:      strings.TrimSpace(os.Getenv("ADMIN_SEED_EMAIL")),
		AdminSeedPass:       os.Getenv("ADMIN_SEED_PASSWORD"),
		SandboxToolsEnabled: envBool("SANDBOX_TOOLS_ENABLED", false),
		Dojah: Dojah{
			AppID:         os.Getenv("DOJAH_APP_ID"),
			SecretKey:     os.Getenv("DOJAH_SECRET_KEY"),
			PublicKey:     os.Getenv("DOJAH_PUBLIC_KEY"),
			WidgetID:      strings.TrimSpace(os.Getenv("DOJAH_WIDGET_ID")),
			BaseURL:       strings.TrimRight(env("DOJAH_BASE_URL", "https://sandbox.dojah.io"), "/"),
			WebhookSecret: os.Getenv("DOJAH_WEBHOOK_SECRET"),
		},
		Paystack: Paystack{
			SecretKey:          os.Getenv("PAYSTACK_SECRET_KEY"),
			PublicKey:          os.Getenv("PAYSTACK_PUBLIC_KEY"),
			BaseURL:            strings.TrimRight(env("PAYSTACK_BASE_URL", "https://api.paystack.co"), "/"),
			PreferredBank:      strings.TrimSpace(os.Getenv("PAYSTACK_PREFERRED_BANK")),
			WebhookSecret:      os.Getenv("PAYSTACK_WEBHOOK_SECRET"),
			AllowLiveTransfers: envBool("PAYSTACK_ALLOW_LIVE_TRANSFERS", false),
		},
		Monnify: Monnify{
			APIKey:       os.Getenv("MONNIFY_API_KEY"),
			SecretKey:    os.Getenv("MONNIFY_SECRET_KEY"),
			ContractCode: strings.TrimSpace(os.Getenv("MONNIFY_CONTRACT_CODE")),
			BaseURL:      strings.TrimRight(env("MONNIFY_BASE_URL", "https://sandbox.monnify.com"), "/"),
		},
		Email: Email{
			APIToken: os.Getenv("EMAIL_API_TOKEN"),
			From:     os.Getenv("EMAIL_FROM"),
			FromName: env("EMAIL_FROM_NAME", "PaySplit"),
		},
	}

	// Sandbox tools stay off unless explicitly enabled, even in production.
	// (Honors SANDBOX_TOOLS_ENABLED in all environments.)

	// The salary-account provider defaults to Monnify when its credentials are
	// present, otherwise Paystack. DVA_PROVIDER overrides the choice.
	c.DVAProvider = strings.ToLower(strings.TrimSpace(os.Getenv("DVA_PROVIDER")))
	if c.DVAProvider == "" {
		if c.Monnify.Configured() {
			c.DVAProvider = "monnify"
		} else {
			c.DVAProvider = "paystack"
		}
	}

	if err := c.validate(); err != nil {
		return Config{}, err
	}

	return c, nil
}

func (c Config) validate() error {
	var problems []string

	if len(c.JWTSecret) < 32 {
		problems = append(problems, "JWT_SECRET must be at least 32 characters")
	}
	if len(c.RefreshSalt) < 32 {
		problems = append(problems, "REFRESH_TOKEN_PEPPER must be at least 32 characters")
	}
	if c.Port == "" {
		problems = append(problems, "PORT must not be empty")
	}
	if c.KYCProvider != "dojah" && c.KYCProvider != "fake" {
		problems = append(problems, `KYC_PROVIDER must be "dojah" or "fake"`)
	}
	if c.IsProduction() {
		if c.DatabaseURL == "" {
			problems = append(problems, "DATABASE_URL is required in production")
		}
		if c.KYCProvider == "fake" {
			problems = append(problems, "KYC_PROVIDER=fake is not allowed in production")
		}
		for _, origin := range c.CORSOrigins {
			if origin == "*" {
				problems = append(problems, "CORS_ORIGINS must not contain * in production")
			}
		}
		if c.AdminSeedEmail == "" {
			problems = append(problems, "ADMIN_SEED_EMAIL is required in production")
		}
	}
	switch c.DVAProvider {
	case "", "paystack":
	case "monnify":
		if !c.Monnify.Configured() {
			problems = append(problems, "DVA_PROVIDER=monnify needs MONNIFY_API_KEY, MONNIFY_SECRET_KEY and MONNIFY_CONTRACT_CODE")
		}
	default:
		problems = append(problems, `DVA_PROVIDER must be "paystack" or "monnify"`)
	}

	if len(problems) > 0 {
		return errors.New("config: " + strings.Join(problems, "; "))
	}

	return nil
}

// IsProduction tells the HTTP layer to use strict cookies and no test helpers.
func (c Config) IsProduction() bool { return c.AppEnv == "production" }

// DojahSandbox reports whether KYC calls target Dojah's sandbox API.
func (c Config) DojahSandbox() bool {
	return strings.Contains(strings.ToLower(c.Dojah.BaseURL), "sandbox.dojah.io")
}

// DatabaseReady reports if the database URL is set.
func (c Config) DatabaseReady() bool { return c.DatabaseURL != "" }

// PaystackPreferredBank returns the dedicated-account bank slug. Test keys
// default to Paystack's test bank; live keys default to Paystack-Titan.
func (c Config) PaystackPreferredBank() string {
	if bank := strings.TrimSpace(c.Paystack.PreferredBank); bank != "" {
		return bank
	}
	if strings.HasPrefix(c.Paystack.SecretKey, "sk_test_") {
		return "test-bank"
	}
	return "titan-paystack"
}

// ValidateForMoney is a last check before provider calls.
func (c Config) ValidateForMoney() error {
	var problems []string
	if c.Paystack.SecretKey == "" {
		problems = append(problems, "PAYSTACK_SECRET_KEY is not set")
	}
	if c.Paystack.BaseURL == "" {
		problems = append(problems, "PAYSTACK_BASE_URL is not set")
	}
	if c.KYCProvider == "dojah" && (c.Dojah.AppID == "" || c.Dojah.SecretKey == "") {
		problems = append(problems, "DOJAH_APP_ID and DOJAH_SECRET_KEY are needed for KYC")
	}
	if c.DVAProvider == "monnify" && !c.Monnify.Configured() {
		problems = append(problems, "DVA_PROVIDER=monnify needs MONNIFY_API_KEY, MONNIFY_SECRET_KEY and MONNIFY_CONTRACT_CODE")
	}
	if len(problems) > 0 {
		return fmt.Errorf("config: %s", strings.Join(problems, "; "))
	}
	return nil
}

func env(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func envBool(key string, fallback bool) bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(key))) {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	default:
		return fallback
	}
}

func splitList(raw string) []string {
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
