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
