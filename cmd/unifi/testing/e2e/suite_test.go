//go:build e2e

// Package e2e_test drives the built unifi binary as a subprocess against the
// dockerized mock controller, the way a user would. Run it with
// `mise run e2e`, which builds the binary, starts the mock with docker
// compose and tears it down again.
//
// The suite is configured through the environment:
//
//	UNIFI_E2E_BINARY            path to the unifi binary (required)
//	UNIFI_E2E_URL               address of the mock, default https://localhost:8443
//	UNIFI_E2E_API_KEY           API key with full access, default demo-api-key
//	UNIFI_E2E_READONLY_API_KEY  API key that may only read, default demo-readonly-key
//
// The mock keeps its state for as long as its container runs, so every spec
// that changes something puts it back with DeferCleanup. That keeps the suite
// repeatable against the same container.
package e2e_test

import (
	"context"
	"crypto/tls"
	"encoding/pem"
	"net"
	"net/url"
	"os"
	"testing"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

const (
	envBinary         = "UNIFI_E2E_BINARY"
	envURL            = "UNIFI_E2E_URL"
	envAPIKey         = "UNIFI_E2E_API_KEY"
	envReadOnlyAPIKey = "UNIFI_E2E_READONLY_API_KEY"

	defaultURL            = "https://localhost:8443"
	defaultAPIKey         = "demo-api-key"
	defaultReadOnlyAPIKey = "demo-readonly-key"

	// commandTimeout bounds one invocation of the binary.
	commandTimeout = 30 * time.Second

	// readyTimeout bounds the wait for the mock controller.
	readyTimeout = 30 * time.Second

	// dialTimeout bounds one connection attempt to the mock controller.
	dialTimeout = 3 * time.Second
)

// suite is the configuration shared by every spec, filled by BeforeSuite.
type suite struct {
	// binary is the path of the unifi binary under test.
	binary string

	// url is the address of the mock controller.
	url string

	// apiKey is the API key with full access.
	apiKey string

	// readOnlyAPIKey is the API key that may only read.
	readOnlyAPIKey string

	// certificatePEM is the mock controller's self-signed certificate.
	certificatePEM []byte

	// cloudURL is the address of the mock cloud, served by the mock
	// controller below /cloud with the same self-signed certificate.
	cloudURL string
}

// shared holds the suite configuration. Ginkgo builds the spec tree before
// BeforeSuite runs, so specs read it through this pointer at run time.
var shared = &suite{} //nolint:gochecknoglobals // Ginkgo shares suite state between BeforeSuite and the specs

func TestE2E(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "unifi end-to-end suite")
}

var _ = BeforeSuite(func(ctx SpecContext) {
	binary := os.Getenv(envBinary)
	if binary == "" {
		Skip("the end-to-end suite needs the built binary: set " + envBinary + " to its path, or run `mise run e2e`")
	}

	info, statErr := os.Stat(binary)
	Expect(statErr).NotTo(HaveOccurred(), "%s must point at the unifi binary", envBinary)
	Expect(info.Mode().IsRegular()).To(BeTrue(), "%s must point at a file", envBinary)

	shared.binary = binary
	shared.url = envOr(envURL, defaultURL)
	shared.apiKey = envOr(envAPIKey, defaultAPIKey)
	shared.readOnlyAPIKey = envOr(envReadOnlyAPIKey, defaultReadOnlyAPIKey)

	By("waiting for the mock controller at " + shared.url)

	target, parseErr := url.Parse(shared.url)
	Expect(parseErr).NotTo(HaveOccurred())

	Eventually(ctx, func() error {
		certificatePEM, fetchErr := fetchCertificate(ctx, target.Host)
		shared.certificatePEM = certificatePEM

		return fetchErr
	}).WithTimeout(readyTimeout).WithPolling(time.Second).Should(Succeed(),
		"the mock controller must serve HTTPS at %s; start it with `mise run e2e:up`", shared.url)

	shared.cloudURL = shared.url + "/cloud"
}, NodeTimeout(2*readyTimeout))

// fetchCertificate returns the leaf certificate the server at host presents,
// PEM encoded, the way `openssl s_client` would export it.
func fetchCertificate(ctx context.Context, host string) ([]byte, error) {
	dialer := &tls.Dialer{
		NetDialer: &net.Dialer{Timeout: dialTimeout},
		// The certificate is fetched to be trusted explicitly afterwards.
		Config: &tls.Config{InsecureSkipVerify: true},
	}

	connection, dialErr := dialer.DialContext(ctx, "tcp", host)
	if dialErr != nil {
		return nil, dialErr
	}
	defer connection.Close() //nolint:errcheck // nothing useful to do when closing a probe connection fails

	tlsConnection, isTLS := connection.(*tls.Conn)
	if !isTLS {
		return nil, net.ErrClosed
	}

	certificates := tlsConnection.ConnectionState().PeerCertificates
	if len(certificates) == 0 {
		return nil, net.ErrClosed
	}

	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: certificates[0].Raw}), nil
}

// envOr returns the value of an environment variable, or fallback when it is
// unset or empty.
func envOr(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}

	return fallback
}
