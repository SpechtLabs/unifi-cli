package transport

import (
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net"
	"net/http"
	"os"
	"time"

	humane "github.com/sierrasoftworks/humane-errors-go"
)

const (
	dialTimeout         = 10 * time.Second
	tlsHandshakeTimeout = 10 * time.Second
	idleConnTimeout     = 90 * time.Second
	maxIdleConns        = 16
)

// HTTPClient builds the HTTP client a Client would use from the TLS and
// timeout options: WithInsecureSkipVerify, WithCAFile and WithTimeout. It is
// for the clients of other services that have to reach a host under the same
// TLS settings as a controller. It fails when the CA file cannot be loaded.
func HTTPClient(setters ...Option) (*http.Client, humane.Error) {
	return buildHTTPClient(resolve(setters))
}

// buildHTTPClient returns the injected HTTP client or builds one from the TLS
// options.
func buildHTTPClient(resolved options) (*http.Client, humane.Error) {
	if resolved.httpClient != nil {
		return resolved.httpClient, nil
	}

	tlsConfig := &tls.Config{
		MinVersion:         tls.VersionTLS12,
		InsecureSkipVerify: resolved.insecureSkipVerify, //nolint:gosec // opt-in for controllers with self-signed certificates
	}

	if resolved.caFile != "" {
		pool, poolErr := loadCAFile(resolved.caFile)
		if poolErr != nil {
			return nil, poolErr
		}

		tlsConfig.RootCAs = pool
	}

	dialer := &net.Dialer{Timeout: dialTimeout}

	return &http.Client{
		Timeout: resolved.timeout,
		Transport: &http.Transport{
			Proxy:                 http.ProxyFromEnvironment,
			DialContext:           dialer.DialContext,
			TLSClientConfig:       tlsConfig,
			TLSHandshakeTimeout:   tlsHandshakeTimeout,
			IdleConnTimeout:       idleConnTimeout,
			MaxIdleConns:          maxIdleConns,
			ForceAttemptHTTP2:     true,
			ExpectContinueTimeout: time.Second,
		},
	}, nil
}

// loadCAFile returns the system roots extended by the certificates in path.
func loadCAFile(path string) (*x509.CertPool, humane.Error) {
	pem, readErr := os.ReadFile(path) //nolint:gosec // the path comes from the user's own configuration
	if readErr != nil {
		return nil, humane.Wrap(readErr, fmt.Sprintf("The CA file %q cannot be read.", path),
			"Check the `caFile` path in the controller's configuration and that the file is readable.")
	}

	pool, poolErr := x509.SystemCertPool()
	if poolErr != nil || pool == nil {
		pool = x509.NewCertPool()
	}

	if !pool.AppendCertsFromPEM(pem) {
		return nil, humane.New(fmt.Sprintf("The CA file %q contains no PEM certificate.", path),
			"Export the controller's certificate in PEM format (a file starting with `-----BEGIN CERTIFICATE-----`).")
	}

	return pool, nil
}
