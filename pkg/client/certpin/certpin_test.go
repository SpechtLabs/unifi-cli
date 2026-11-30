package certpin_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"testing"
	"time"

	"github.com/spechtlabs/unifi-cli/pkg/client/certpin"
)

// issue creates a certificate signed by parent, or self-signed without one.
func issue(t *testing.T, commonName string, authority bool, parent *x509.Certificate, parentKey *ecdsa.PrivateKey) (*x509.Certificate, *ecdsa.PrivateKey) {
	t.Helper()

	key, keyErr := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if keyErr != nil {
		t.Fatalf("generate a key: %v", keyErr)
	}

	template := &x509.Certificate{
		SerialNumber:          big.NewInt(time.Now().UnixNano()),
		Subject:               pkix.Name{CommonName: commonName},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(24 * time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		IsCA:                  authority,
		IPAddresses:           []net.IP{net.ParseIP("127.0.0.1")},
		DNSNames:              []string{"localhost"},
	}

	signer, signerKey := template, key
	if parent != nil {
		signer, signerKey = parent, parentKey
	}

	raw, createErr := x509.CreateCertificate(rand.Reader, template, signer, &key.PublicKey, signerKey)
	if createErr != nil {
		t.Fatalf("create a certificate: %v", createErr)
	}

	certificate, parseErr := x509.ParseCertificate(raw)
	if parseErr != nil {
		t.Fatalf("parse the certificate: %v", parseErr)
	}

	return certificate, key
}

// serve starts a TLS server that presents a chain.
func serve(t *testing.T, key *ecdsa.PrivateKey, chain ...*x509.Certificate) *httptest.Server {
	t.Helper()

	raw := make([][]byte, 0, len(chain))
	for _, certificate := range chain {
		raw = append(raw, certificate.Raw)
	}

	server := httptest.NewUnstartedServer(http.NotFoundHandler())
	server.TLS = &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{{Certificate: raw, PrivateKey: key}}}
	server.StartTLS()
	t.Cleanup(server.Close)

	return server
}

func TestFetch(t *testing.T) {
	t.Parallel()

	selfSigned, selfKey := issue(t, "unifi.local", false, nil, nil)
	authority, authorityKey := issue(t, "Home Lab CA", true, nil, nil)
	leaf, leafKey := issue(t, "console.lab", false, authority, authorityKey)

	cases := []struct {
		name          string
		server        *httptest.Server
		wantSubject   string
		wantAuthority bool
		wantRaw       []byte
	}{
		{name: "a self-signed server certificate is pinned itself", server: serve(t, selfKey, selfSigned), wantSubject: "unifi.local", wantRaw: selfSigned.Raw},
		{name: "a chain with its authority pins the authority", server: serve(t, leafKey, leaf, authority), wantSubject: "Home Lab CA", wantAuthority: true, wantRaw: authority.Raw},
		{name: "a chain without its authority pins the server certificate", server: serve(t, leafKey, leaf), wantSubject: "console.lab", wantRaw: leaf.Raw},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			fetched, fetchErr := certpin.Fetch(t.Context(), tc.server.URL+"/proxy/network", 5*time.Second)
			if fetchErr != nil {
				t.Fatalf("Fetch: %v", fetchErr)
			}

			if fetched.Subject != tc.wantSubject || fetched.Authority != tc.wantAuthority {
				t.Errorf("pinned %q (authority %t), want %q (authority %t)", fetched.Subject, fetched.Authority, tc.wantSubject, tc.wantAuthority)
			}

			block, _ := pem.Decode(fetched.PEM)
			if block == nil || block.Type != "CERTIFICATE" || string(block.Bytes) != string(tc.wantRaw) {
				t.Errorf("the PEM does not hold the expected certificate")
			}

			if !regexp.MustCompile(`^([0-9A-F]{2}:){31}[0-9A-F]{2}$`).MatchString(fetched.Fingerprint) {
				t.Errorf("fingerprint %q is not SHA-256 in colon-separated upper-case hex", fetched.Fingerprint)
			}

			if fetched.NotAfter.Before(time.Now()) {
				t.Errorf("NotAfter = %s, want the certificate's expiry", fetched.NotAfter)
			}

			// A client that trusts exactly the pinned certificate reaches the
			// server; a client that trusts another one does not.
			path := filepath.Join(t.TempDir(), "certs", "console.pem")
			if saveErr := certpin.Save(path, fetched); saveErr != nil {
				t.Fatalf("Save: %v", saveErr)
			}

			info, statErr := os.Stat(path)
			if statErr != nil || info.Mode().Perm() != 0o600 {
				t.Fatalf("the pinned file: %v, mode %v", statErr, info.Mode().Perm())
			}

			if getErr := get(t, tc.server.URL, path); getErr != nil {
				t.Errorf("a connection with the pinned certificate failed: %v", getErr)
			}

			other, otherKey := issue(t, "somewhere.else", false, nil, nil)
			_ = otherKey

			otherPath := filepath.Join(t.TempDir(), "other.pem")
			if saveErr := certpin.Save(otherPath, certpin.Choose([]*x509.Certificate{other})); saveErr != nil {
				t.Fatalf("Save: %v", saveErr)
			}

			if getErr := get(t, tc.server.URL, otherPath); getErr == nil {
				t.Errorf("a connection that trusts another certificate succeeded")
			}
		})
	}
}

// get requests a URL trusting only the certificates in a PEM file.
func get(t *testing.T, address, caFile string) error {
	t.Helper()

	data, readErr := os.ReadFile(caFile)
	if readErr != nil {
		t.Fatalf("read %s: %v", caFile, readErr)
	}

	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(data) {
		t.Fatalf("%s holds no certificate", caFile)
	}

	client := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}}}

	request, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, address, nil)

	response, requestErr := client.Do(request)
	if requestErr != nil {
		return requestErr
	}

	return response.Body.Close()
}

func TestFetchFailures(t *testing.T) {
	t.Parallel()

	plain := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(plain.Close)

	cases := []struct {
		name    string
		address string
	}{
		{name: "an http address has no certificate", address: plain.URL},
		{name: "not an address", address: "::not a url::"},
		{name: "an address without a host", address: "https://"},
		{name: "nothing listens", address: "https://127.0.0.1:1"},
		{name: "a server that does not speak TLS", address: "https" + plain.URL[len("http"):]},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			_, fetchErr := certpin.Fetch(t.Context(), tc.address, 2*time.Second)
			if fetchErr == nil || len(fetchErr.Advice()) == 0 {
				t.Errorf("Fetch error = %v, want a failure with advice", fetchErr)
			}
		})
	}
}

func TestSaveReplacesAndReportsFailure(t *testing.T) {
	t.Parallel()

	first, _ := issue(t, "first", false, nil, nil)
	second, _ := issue(t, "second", false, nil, nil)
	path := filepath.Join(t.TempDir(), "certs", "console.pem")

	for _, certificate := range []*x509.Certificate{first, second} {
		if saveErr := certpin.Save(path, certpin.Choose([]*x509.Certificate{certificate})); saveErr != nil {
			t.Fatalf("Save: %v", saveErr)
		}
	}

	data, _ := os.ReadFile(path)

	block, rest := pem.Decode(data)
	if block == nil || string(block.Bytes) != string(second.Raw) || len(rest) != 0 {
		t.Errorf("the file does not hold exactly the certificate pinned last")
	}

	if listed, _ := os.ReadDir(filepath.Dir(path)); len(listed) != 1 {
		t.Errorf("temporary files were left behind: %v", listed)
	}

	blocker := filepath.Join(t.TempDir(), "certs")
	if writeErr := os.WriteFile(blocker, []byte("in the way"), 0o600); writeErr != nil {
		t.Fatalf("prepare: %v", writeErr)
	}

	saveErr := certpin.Save(filepath.Join(blocker, "console.pem"), certpin.Choose([]*x509.Certificate{first}))
	if saveErr == nil || len(saveErr.Advice()) == 0 {
		t.Errorf("Save error = %v, want a failure with advice", saveErr)
	}
}
