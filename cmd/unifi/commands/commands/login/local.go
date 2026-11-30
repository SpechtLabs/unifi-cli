package login

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/internal/app"
	"github.com/spechtlabs/unifi-cli/pkg/client/certpin"
	appconfig "github.com/spechtlabs/unifi-cli/pkg/config"
	"github.com/spechtlabs/unifi-cli/pkg/credential"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/notice"
	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
	loginview "github.com/spechtlabs/unifi-cli/pkg/tui/views/login"
)

// local signs in to one controller on the local network: it checks the
// address and the key by asking the controller for its version and sites.
func (session *signIn) local(ctx context.Context) (loginview.Result, humane.Error) {
	address, addressErr := session.localAddress(ctx)
	if addressErr != nil {
		return loginview.Result{}, addressErr
	}

	baseURL, urlErr := app.NetworkURL(address)
	if urlErr != nil {
		return loginview.Result{}, urlErr
	}

	connection := app.Connection{
		BaseURL:               baseURL,
		InsecureSkipTLSVerify: session.values.insecure,
		CAFile:                session.values.caFile,
	}

	connection, sites, verifyErr := session.verifyLocal(ctx, connection)
	if verifyErr != nil {
		session.discardPin()

		return loginview.Result{}, verifyErr
	}

	site, siteErr := session.pickSite(ctx, sites, address, true)
	if siteErr != nil {
		session.discardPin()

		return loginview.Result{}, siteErr
	}

	hint, hintErr := session.contextName(ctx, hostName(baseURL))
	if hintErr != nil {
		session.discardPin()

		return loginview.Result{}, hintErr
	}

	return session.save(ctx, setup{
		mode:    loginview.ModeLocal,
		account: appconfig.Account{Type: appconfig.AccountLocal},
		secret:  credential.Secret{APIKey: connection.APIKey},
		plans: []plan{{
			hint:   hint,
			target: address,
			site:   site.Name,
			controller: appconfig.Controller{
				Address:               address,
				InsecureSkipTLSVerify: connection.InsecureSkipTLSVerify,
				CAFile:                connection.CAFile,
			},
			pinned: session.pinned,
		}},
	})
}

// localAddress returns the controller's address from --address or the
// wizard.
func (session *signIn) localAddress(ctx context.Context) (string, humane.Error) {
	if address := strings.TrimSpace(session.values.address); address != "" {
		return address, nil
	}

	if !session.interactive() {
		return "", humane.New("`unifi login --local` needs the controller's address, and no terminal is attached to ask for it.",
			"Pass `--"+flagAddress+" <url>`, for example `--"+flagAddress+" https://unifi.local` or `--"+flagAddress+" https://192.168.1.1`.")
	}

	session.welcome(loginview.ModeLocal)

	return session.prompter.Input(ctx, support.InputRequest{
		Title:       questionAddress,
		Description: []string{"The address you open the console at in the browser, such as https://unifi.local or https://192.168.1.1."},
		Placeholder: "https://unifi.local",
		Validate: func(answer string) string {
			if _, invalid := app.NetworkURL(answer); invalid != nil {
				return invalid.Error()
			}

			return ""
		},
	})
}

// verifyLocal finds an API key the controller accepts and returns the
// connection that worked with the controller's sites. On the wizard a key
// that is rejected is asked for again, and a certificate that is not trusted
// can be accepted for this controller.
func (session *signIn) verifyLocal(ctx context.Context, connection app.Connection) (app.Connection, []api.Site, humane.Error) {
	for attempt := 1; ; attempt++ {
		key, source, keyErr := session.apiKey(ctx, loginview.ModeLocal)
		if keyErr != nil {
			return app.Connection{}, nil, keyErr
		}

		connection.APIKey = key

		info, sites, checkErr := session.checkLocal(ctx, connection)
		if checkErr != nil && untrustedCertificate(checkErr) && !connection.InsecureSkipTLSVerify && connection.CAFile == "" {
			trusted, trustErr := session.trustCertificate(ctx, connection, checkErr)
			if trustErr != nil {
				return app.Connection{}, nil, trustErr
			}

			connection = trusted
			info, sites, checkErr = session.checkLocal(ctx, connection)
		}

		if checkErr == nil {
			session.progressf("The controller answers: UniFi Network %s, %s.", info.ApplicationVersion, format.Plural(len(sites), "site", "sites"))

			return connection, sites, nil
		}

		if source != keyAsked || !rejected(checkErr) || attempt >= maxAttempts {
			return app.Connection{}, nil, signInFailure(checkErr,
				fmt.Sprintf("The sign-in to the controller at %q failed.", session.values.address),
				"Check that the key was created on this console under Settings → Control Plane → Integrations.",
				"A Site Manager API key from "+loginview.CloudURL+" is a cloud key: sign in with `unifi login` without `--local`.")
		}

		session.warn(humane.New("The controller did not accept this API key.",
			"Check that it was copied completely, then paste it again."))
	}
}

// checkLocal asks the controller for its version and its sites.
func (session *signIn) checkLocal(ctx context.Context, connection app.Connection) (api.Info, []api.Site, humane.Error) {
	callCtx, cancel := context.WithTimeout(ctx, validationTimeout)
	defer cancel()

	client := session.cfg.application.Client(connection)

	info, infoErr := client.Info(callCtx)
	if infoErr != nil {
		return api.Info{}, nil, infoErr
	}

	sites, sitesErr := client.Sites(callCtx)
	if sitesErr != nil {
		return api.Info{}, nil, sitesErr
	}

	return info, sites, nil
}

// The choices of the wizard for a certificate that is not trusted.
const (
	choicePin   = "Pin this certificate"
	choiceSkip  = "Skip verification"
	choiceAbort = "Abort"
)

// pendingSuffix marks a pinned certificate that is not yet part of a saved
// controller.
const pendingSuffix = ".pending.pem"

// trustCertificate decides what to do about a certificate that this machine
// does not trust, which is normal for a console with its factory
// certificate. The certificate can be pinned: saved and trusted for this
// controller, and only it, so that the connection stays verified and a
// different certificate later is an error. Verification can also be skipped,
// which is the weaker choice. Scripts decide with --pin-certificate or
// --insecure-skip-tls-verify; on the wizard the user sees the certificate's
// fingerprint and chooses. It returns the connection to continue with.
func (session *signIn) trustCertificate(ctx context.Context, connection app.Connection, cause humane.Error) (app.Connection, humane.Error) {
	refusal := signInFailure(cause, fmt.Sprintf("The TLS certificate of the controller at %q is not trusted.", session.values.address),
		"Consoles ship with a self-signed certificate. Pass `--"+flagPin+"` to trust exactly the certificate the controller presents now; compare the fingerprint it prints with the one the console shows.",
		"Or export the console's certificate and pass it with `--"+flagCAFile+" <file.pem>`.",
		"`--"+flagInsecure+"` skips the verification altogether, which is the weakest choice.",
		"If you did not expect this, check the address: someone may be intercepting the connection.")

	if !session.values.pin && !session.interactive() {
		return app.Connection{}, refusal
	}

	presented, fetchErr := certpin.Fetch(ctx, connection.BaseURL, validationTimeout)
	if fetchErr != nil {
		return app.Connection{}, fetchErr
	}

	choice := choicePin

	if !session.values.pin {
		asked, askErr := session.askCertificate(ctx, presented)
		if askErr != nil {
			return app.Connection{}, askErr
		}

		choice = asked
	}

	switch choice {
	case choiceSkip:
		connection.InsecureSkipTLSVerify = true

		return connection, nil
	case choiceAbort:
		return app.Connection{}, refusal
	}

	return session.pin(ctx, connection, presented)
}

// certificateFacts describes a presented certificate for the user to
// compare with what the console shows.
func certificateFacts(presented certpin.Certificate) []string {
	subject := "Issued to " + presented.Subject
	if presented.Authority {
		subject = "Certificate authority " + presented.Subject
	}

	return []string{
		"SHA-256 fingerprint: " + presented.Fingerprint,
		subject + ", valid until " + presented.NotAfter.UTC().Format(expiryLayout) + ".",
	}
}

// askCertificate shows the presented certificate and asks what to do.
func (session *signIn) askCertificate(ctx context.Context, presented certpin.Certificate) (string, humane.Error) {
	description := append([]string{
		"That is normal for a console with its factory self-signed certificate.",
	}, certificateFacts(presented)...)
	description = append(description,
		"Compare the fingerprint with the one the console shows (in the browser: the padlock, then the certificate).")

	choices := []support.Choice{
		{Label: choicePin, Detail: "trust exactly this certificate for this controller"},
		{Label: choiceSkip, Detail: "trust whatever certificate is presented, now and later"},
		{Label: choiceAbort, Detail: "change nothing"},
	}

	chosen, askErr := session.prompter.Select(ctx, support.SelectRequest{Title: questionCertificate, Description: description, Choices: choices})
	if askErr != nil {
		return "", askErr
	}

	return choices[chosen].Label, nil
}

// pin saves the presented certificate and checks that the controller is
// reachable when exactly that certificate is trusted. A certificate that is
// not valid for the address (a factory certificate names "unifi.local", not
// an IP address) cannot be pinned; the wizard then offers to skip the
// verification instead.
func (session *signIn) pin(ctx context.Context, connection app.Connection, presented certpin.Certificate) (app.Connection, humane.Error) {
	pending := filepath.Join(session.cfg.certificateDir, hostName(connection.BaseURL)+pendingSuffix)

	if saveErr := certpin.Save(pending, presented); saveErr != nil {
		return app.Connection{}, saveErr
	}

	session.pinned = pending

	// Scripts do not see the wizard's question: they get the fingerprint on
	// the diagnostics stream to compare or to record.
	if !session.interactive() {
		facts := certificateFacts(presented)
		session.scope.Note(notice.Info(session.scope.Theme, "Pinning the certificate the controller presents.", facts...).Render(session.scope.Width))
	}

	pinnedConnection := connection
	pinnedConnection.CAFile = pending

	_, _, checkErr := session.checkLocal(ctx, pinnedConnection)
	if checkErr == nil || !untrustedCertificate(checkErr) {
		// Trusted now. Any other failure, such as a rejected key, is for the
		// caller, which checks again.
		return pinnedConnection, nil
	}

	session.discardPin()

	mismatch := signInFailure(checkErr,
		fmt.Sprintf("The certificate cannot be pinned: it is not valid for the address %q.", session.values.address),
		"Use the name the certificate was issued to as the address, for example `--"+flagAddress+" https://"+presented.Subject+"`.",
		"Or pass `--"+flagInsecure+"` to skip the verification for this controller.")

	if !session.interactive() {
		return app.Connection{}, mismatch
	}

	session.warn(mismatch)

	skip, askErr := session.prompter.Confirm(ctx, support.ConfirmRequest{
		Title:       questionInsecure,
		Description: []string{"Skipping trusts whatever certificate the controller presents, now and later, for this controller only."},
	})
	if askErr != nil {
		return app.Connection{}, askErr
	}

	if !skip {
		return app.Connection{}, mismatch
	}

	connection.InsecureSkipTLSVerify = true

	return connection, nil
}

// discardPin removes a pinned certificate that did not become part of a
// saved controller.
func (session *signIn) discardPin() {
	if session.pinned == "" {
		return
	}

	_ = os.Remove(session.pinned)
	session.pinned = ""
}

// untrustedCertificate reports whether a failure is a certificate that could
// not be verified.
func untrustedCertificate(err error) bool {
	var (
		unknownAuthority x509.UnknownAuthorityError
		hostname         x509.HostnameError
		invalid          x509.CertificateInvalidError
		verification     *tls.CertificateVerificationError
	)

	return errors.As(err, &unknownAuthority) || errors.As(err, &hostname) ||
		errors.As(err, &invalid) || errors.As(err, &verification)
}

// hostName derives a context name from a controller's URL: the first label
// of a host name ("unifi" for unifi.local), or the whole IP address.
func hostName(baseURL string) string {
	parsed, parseErr := url.Parse(baseURL)
	if parseErr != nil || parsed.Hostname() == "" {
		return "local"
	}

	host := parsed.Hostname()
	if net.ParseIP(host) != nil {
		return host
	}

	label, _, _ := strings.Cut(host, ".")

	return slug(label)
}
