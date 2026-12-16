package config

import "testing"

func TestConfigDojahSandbox(t *testing.T) {
	if !(Config{Dojah: Dojah{BaseURL: "https://sandbox.dojah.io"}}).DojahSandbox() {
		t.Fatal("sandbox base URL not detected")
	}
	if (Config{Dojah: Dojah{BaseURL: "https://api.dojah.io"}}).DojahSandbox() {
		t.Fatal("production base URL detected as sandbox")
	}
}

func TestConfigPaystackPreferredBank(t *testing.T) {
	if got := (Config{Paystack: Paystack{SecretKey: "sk_test_abc"}}).PaystackPreferredBank(); got != "test-bank" {
		t.Fatalf("test mode preferred bank = %q, want test-bank", got)
	}
	if got := (Config{Paystack: Paystack{SecretKey: "sk_live_abc"}}).PaystackPreferredBank(); got != "titan-paystack" {
		t.Fatalf("live mode preferred bank = %q, want titan-paystack", got)
	}
	if got := (Config{Paystack: Paystack{SecretKey: "sk_test_abc", PreferredBank: "wema-bank"}}).PaystackPreferredBank(); got != "wema-bank" {
		t.Fatalf("override preferred bank = %q, want wema-bank", got)
	}
}

func TestConfigDVAProvider(t *testing.T) {
	t.Setenv("JWT_SECRET", "01234567890123456789012345678901")
	t.Setenv("REFRESH_TOKEN_PEPPER", "01234567890123456789012345678901")
	t.Setenv("DVA_PROVIDER", "")
	t.Setenv("MONNIFY_API_KEY", "")
	t.Setenv("MONNIFY_SECRET_KEY", "")
	t.Setenv("MONNIFY_CONTRACT_CODE", "")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.DVAProvider != "paystack" {
		t.Fatalf("default DVAProvider = %q, want paystack", cfg.DVAProvider)
	}

	t.Setenv("MONNIFY_API_KEY", "mk_test")
	t.Setenv("MONNIFY_SECRET_KEY", "ms_test")
	t.Setenv("MONNIFY_CONTRACT_CODE", "contract")
	cfg, err = Load()
	if err != nil {
		t.Fatalf("Load with monnify: %v", err)
	}
	if cfg.DVAProvider != "monnify" {
		t.Fatalf("DVAProvider = %q, want monnify when creds are set", cfg.DVAProvider)
	}
	if cfg.Monnify.BaseURL != "https://sandbox.monnify.com" {
		t.Fatalf("Monnify BaseURL = %q", cfg.Monnify.BaseURL)
	}

	t.Setenv("DVA_PROVIDER", "monnify")
	t.Setenv("MONNIFY_CONTRACT_CODE", "")
	if _, err := Load(); err == nil {
		t.Fatal("Load should fail when DVA_PROVIDER=monnify has no contract code")
	}
	t.Setenv("DVA_PROVIDER", "bogus")
	if _, err := Load(); err == nil {
		t.Fatal("Load should fail on an unknown DVA_PROVIDER")
	}
}
