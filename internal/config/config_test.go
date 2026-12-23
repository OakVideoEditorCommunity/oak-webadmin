package config

import "testing"

func TestTLSClientCertificateRequiresKey(t *testing.T) {
	cfg := Default(t.TempDir())
	cfg.PGSSLCert = "/tls/client.crt"
	if err := cfg.Validate(); err == nil {
		t.Fatal("certificate without a private key was accepted")
	}
	cfg.PGSSLKey = "/tls/client.key"
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
}
