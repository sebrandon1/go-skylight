package lib

import (
	"crypto/tls"
	"crypto/x509"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
)

// The client relies on Go's TLS defaults for hybrid post-quantum key
// exchange. A custom TLSClientConfig whose CurvePreferences leaves out
// tls.X25519MLKEM768 silently drops ML-KEM.
func TestPQCDefaultHTTPClientKeepsGoTLSDefaults(t *testing.T) {
	tr, ok := newHTTPClient().Transport.(*http.Transport)
	if !ok {
		t.Fatalf("default transport is %T, want *http.Transport", newHTTPClient().Transport)
	}
	cfg := tr.TLSClientConfig
	if cfg == nil || len(cfg.CurvePreferences) == 0 {
		return
	}
	if !slices.Contains(cfg.CurvePreferences, tls.X25519MLKEM768) {
		t.Fatalf("default transport sets CurvePreferences %v without X25519MLKEM768; keep Go defaults or include tls.X25519MLKEM768", cfg.CurvePreferences)
	}
}

// Catches a downgrade from the go.mod go directive or GODEBUG=tlsmlkem=0 by
// making a request through the real client transport.
func TestPQCClientNegotiatesMLKEM(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer srv.Close()

	pool := x509.NewCertPool()
	pool.AddCert(srv.Certificate())

	hc := newHTTPClient()
	tr := hc.Transport.(*http.Transport).Clone()
	if tr.TLSClientConfig == nil {
		tr.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12}
	}
	tr.TLSClientConfig.RootCAs = pool
	tr.TLSClientConfig.ServerName = "example.com"
	hc.Transport = tr

	resp, err := hc.Get(srv.URL)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	defer resp.Body.Close()

	if got := resp.TLS.CurveID; got != tls.X25519MLKEM768 {
		t.Fatalf("negotiated key exchange %v, want X25519MLKEM768", got)
	}
}
