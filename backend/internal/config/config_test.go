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
