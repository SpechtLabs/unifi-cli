package support

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"path/filepath"

	humane "github.com/sierrasoftworks/humane-errors-go"

	"github.com/spechtlabs/unifi-cli/pkg/client/certpin"
	"github.com/spechtlabs/unifi-cli/pkg/config"
)

// PinMismatch explains a failed TLS verification against a controller whose
// certificate was pinned: the controller no longer presents the certificate
// that `unifi login --pin-certificate` trusted. That is the one case in
// which the usual advice for an untrusted certificate, skipping the
// verification, is dangerous: the certificate may have been renewed, or
// someone may be answering in the controller's place. The error says so,
// shows both fingerprints and names the way to pin the new certificate
// after it was checked.
//
// It returns nil when the failure is not a certificate failure or the
// controller's certificate is not a pinned one, that is, does not lie in
// pinDirectory; callers then show the error as it is.
func PinMismatch(pinDirectory string, controller config.Controller, err error) humane.Error {
	if err == nil || controller.CAFile == "" || filepath.Dir(filepath.Clean(controller.CAFile)) != filepath.Clean(pinDirectory) {
		return nil
	}

	chain, isCertificate := presentedCertificates(err)
	if !isCertificate {
		return nil
	}

	pinned, presented := "unknown, the pinned file cannot be read", "unknown"

	if loaded, loadErr := certpin.Load(controller.CAFile); loadErr == nil {
		pinned = loaded.Fingerprint
	}

	if len(chain) > 0 {
		presented = certpin.Choose(chain).Fingerprint
	}

	return humane.New(
		fmt.Sprintf("The certificate of the controller at %q is not trusted: it no longer matches the certificate pinned for it.", controller.Address),
		"Stop here until you know why: the controller's certificate may have been renewed or replaced, or someone may be intercepting the connection.",
		fmt.Sprintf("Pinned SHA-256 fingerprint: %s.", pinned),
		fmt.Sprintf("Presented SHA-256 fingerprint: %s.", presented),
		fmt.Sprintf("Compare the presented fingerprint with the one the console shows for its certificate. Only when they match, pin the new certificate with `unifi login --local --address %s --pin-certificate`.", controller.Address),
	)
}

// presentedCertificates returns the certificates a server presented when
// their verification failed, server certificate first, and whether err is
// such a failure at all. The chain is empty when the failure does not
// carry it.
func presentedCertificates(err error) ([]*x509.Certificate, bool) {
	if verification, is := errors.AsType[*tls.CertificateVerificationError](err); is {
		return verification.UnverifiedCertificates, true
	}

	if unknown, is := errors.AsType[x509.UnknownAuthorityError](err); is {
		return single(unknown.Cert), true
	}

	if hostname, is := errors.AsType[x509.HostnameError](err); is {
		return single(hostname.Certificate), true
	}

	if invalid, is := errors.AsType[x509.CertificateInvalidError](err); is {
		return single(invalid.Cert), true
	}

	return nil, false
}

// single is the chain of one certificate, or none.
func single(certificate *x509.Certificate) []*x509.Certificate {
	if certificate == nil {
		return nil
	}

	return []*x509.Certificate{certificate}
}
