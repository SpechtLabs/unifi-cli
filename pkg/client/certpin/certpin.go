// Package certpin fetches the TLS certificate a server presents, so that a
// user can trust exactly that certificate instead of switching verification
// off. UniFi consoles ship with a self-signed certificate; pinning it keeps
// the connection verified, and a different certificate showing up later is
// then an error instead of going unnoticed.
package certpin

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	humane "github.com/sierrasoftworks/humane-errors-go"
)

// The permissions of pinned certificates. They are public data, but they
// decide whom the CLI trusts, so only the user may change them.
const (
	directoryMode = 0o700
	fileMode      = 0o600
)

// defaultPort is the port of an https address without one.
const defaultPort = "443"

// pemType is the PEM block type of a certificate.
const pemType = "CERTIFICATE"

// Certificate is the certificate to trust for a server.
type Certificate struct {
	// PEM is the certificate, PEM-encoded.
	PEM []byte

	// Fingerprint is the SHA-256 fingerprint of the certificate as consoles
	// and browsers show it: upper-case hex pairs separated by colons.
	Fingerprint string

	// Subject names whom the certificate was issued to.
	Subject string

	// Issuer names who signed the certificate.
	Issuer string

	// NotAfter is when the certificate expires.
	NotAfter time.Time

	// Authority reports that the pinned certificate is the self-signed
	// authority that signed the server's certificate, not the server's own
	// certificate. Pinning the authority survives the server renewing its
	// certificate.
	Authority bool
}

// Fetch connects to the server of an https address and returns the
// certificate to pin: the self-signed authority at the end of the presented
// chain when the server sends one, and the server's own certificate
// otherwise. The connection is not verified, because finding out what the
// server presents is the point; nothing but the handshake happens on it.
func Fetch(ctx context.Context, address string, timeout time.Duration) (Certificate, humane.Error) {
	host, hostErr := hostPort(address)
	if hostErr != nil {
		return Certificate{}, hostErr
	}

	dialCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	dialer := &tls.Dialer{Config: &tls.Config{
		InsecureSkipVerify: true, //nolint:gosec // G402: the handshake only reads the certificate that is then shown to the user for comparison
		MinVersion:         tls.VersionTLS12,
	}}

	connection, dialErr := dialer.DialContext(dialCtx, "tcp", host)
	if dialErr != nil {
		return Certificate{}, humane.Wrap(dialErr, fmt.Sprintf("The certificate of %q could not be fetched.", host),
			"Check that the address is right and the server is reachable.",
			"Export the certificate from the console instead and pass it with `--ca-file`.")
	}

	defer func() { _ = connection.Close() }()

	secured, isTLS := connection.(*tls.Conn)
	if !isTLS || len(secured.ConnectionState().PeerCertificates) == 0 {
		return Certificate{}, humane.New(fmt.Sprintf("The server at %q presented no certificate.", host),
			"Check that the address uses https and points at the console.")
	}

	return Choose(secured.ConnectionState().PeerCertificates), nil
}

// Choose picks the certificate to pin from the chain a server presented,
// server certificate first: a self-signed authority in the chain when there
// is one, and the server's own certificate otherwise.
func Choose(chain []*x509.Certificate) Certificate {
	chosen, authority := chain[0], false

	for _, candidate := range chain[1:] {
		if candidate.IsCA && candidate.Subject.String() == candidate.Issuer.String() {
			chosen, authority = candidate, true
		}
	}

	return describe(chosen, authority)
}

// describe renders a certificate for pinning.
func describe(certificate *x509.Certificate, authority bool) Certificate {
	sum := sha256.Sum256(certificate.Raw)
	pairs := make([]string, 0, len(sum))

	for _, value := range sum {
		pairs = append(pairs, strings.ToUpper(hex.EncodeToString([]byte{value})))
	}

	return Certificate{
		PEM:         pem.EncodeToMemory(&pem.Block{Type: pemType, Bytes: certificate.Raw}),
		Fingerprint: strings.Join(pairs, ":"),
		Subject:     name(certificate.Subject.CommonName, certificate.Subject.String()),
		Issuer:      name(certificate.Issuer.CommonName, certificate.Issuer.String()),
		NotAfter:    certificate.NotAfter,
		Authority:   authority,
	}
}

// name prefers a common name over a full distinguished name.
func name(common, full string) string {
	if common != "" {
		return common
	}

	return full
}

// Save writes a certificate to path, readable and writable by the user
// only, creating the directory when needed. It replaces a certificate that
// was pinned before.
func Save(path string, certificate Certificate) humane.Error {
	advice := fmt.Sprintf("Check that the directory %q is writable.", filepath.Dir(path))

	if mkdirErr := os.MkdirAll(filepath.Dir(path), directoryMode); mkdirErr != nil {
		return humane.Wrap(mkdirErr, "The directory for pinned certificates could not be created.", advice)
	}

	temporary, createErr := os.CreateTemp(filepath.Dir(path), ".pin-*.pem")
	if createErr != nil {
		return humane.Wrap(createErr, "The certificate could not be saved.", advice)
	}

	_, writeErr := temporary.Write(certificate.PEM)
	chmodErr := temporary.Chmod(fileMode)
	closeErr := temporary.Close()

	for _, failure := range []error{writeErr, chmodErr, closeErr} {
		if failure != nil {
			_ = os.Remove(temporary.Name())

			return humane.Wrap(failure, "The certificate could not be saved.", advice)
		}
	}

	if renameErr := os.Rename(temporary.Name(), path); renameErr != nil {
		_ = os.Remove(temporary.Name())

		return humane.Wrap(renameErr, "The certificate could not be put in place.", advice)
	}

	return nil
}

// Load reads the certificate that was pinned at path.
func Load(path string) (Certificate, humane.Error) {
	advice := "Pin the controller's certificate again with `unifi login --local --pin-certificate`."

	data, readErr := os.ReadFile(path) //nolint:gosec // G304: the pinned certificate the configuration names
	if readErr != nil {
		return Certificate{}, humane.Wrap(readErr, fmt.Sprintf("The pinned certificate %q cannot be read.", path), advice)
	}

	block, _ := pem.Decode(data)
	if block == nil || block.Type != pemType {
		return Certificate{}, humane.New(fmt.Sprintf("The file %q holds no PEM certificate.", path), advice)
	}

	certificate, parseErr := x509.ParseCertificate(block.Bytes)
	if parseErr != nil {
		return Certificate{}, humane.Wrap(parseErr, fmt.Sprintf("The pinned certificate %q cannot be parsed.", path), advice)
	}

	return describe(certificate, certificate.IsCA && certificate.Subject.String() == certificate.Issuer.String()), nil
}

// hostPort extracts "host:port" from an https address.
func hostPort(address string) (string, humane.Error) {
	invalid := humane.New(fmt.Sprintf("%q is not an https address, so there is no certificate to pin.", address),
		"Use an address such as https://unifi.local or https://192.168.1.1.")

	parsed, parseErr := url.Parse(address)
	if parseErr != nil || parsed.Hostname() == "" || !strings.EqualFold(parsed.Scheme, "https") {
		return "", invalid
	}

	port := parsed.Port()
	if port == "" {
		port = defaultPort
	}

	return net.JoinHostPort(parsed.Hostname(), port), nil
}
