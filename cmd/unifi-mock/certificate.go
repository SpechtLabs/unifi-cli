package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"math/big"
	"net"
	"strings"
	"time"
)

const (
	certificateValidity = 365 * 24 * time.Hour
	serialBits          = 127
)

// selfSignedCertificate generates a certificate for the given host names and
// IP addresses, valid for a year from now. Nothing is written to disk.
func selfSignedCertificate(hosts []string, now time.Time) (tls.Certificate, error) {
	key, keyErr := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if keyErr != nil {
		return tls.Certificate{}, keyErr
	}

	serial, serialErr := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), serialBits))
	if serialErr != nil {
		return tls.Certificate{}, serialErr
	}

	template := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: "unifi-mock", Organization: []string{"unifi-cli demo"}},
		NotBefore:             now.Add(-time.Hour),
		NotAfter:              now.Add(certificateValidity),
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
	}

	for _, host := range hosts {
		host = strings.TrimSpace(host)
		if host == "" {
			continue
		}

		if address := net.ParseIP(host); address != nil {
			template.IPAddresses = append(template.IPAddresses, address)

			continue
		}

		template.DNSNames = append(template.DNSNames, host)
	}

	der, createErr := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if createErr != nil {
		return tls.Certificate{}, createErr
	}

	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, nil
}
