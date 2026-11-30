package login

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/internal/app"
	appconfig "github.com/spechtlabs/unifi-cli/pkg/config"
	"github.com/spechtlabs/unifi-cli/pkg/credential"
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
		return loginview.Result{}, verifyErr
	}

	site, siteErr := session.pickSite(ctx, sites, address, true)
	if siteErr != nil {
		return loginview.Result{}, siteErr
	}

	return session.save(ctx, setup{
		mode:    loginview.ModeLocal,
		account: appconfig.Account{Type: appconfig.AccountLocal},
		secret:  credential.Secret{APIKey: connection.APIKey},
		plans: []plan{{
			hint:   hostName(baseURL),
			target: address,
			site:   site.Name,
			controller: appconfig.Controller{
				Address:               address,
				InsecureSkipTLSVerify: connection.InsecureSkipTLSVerify,
				CAFile:                connection.CAFile,
			},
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
			if acceptErr := session.acceptCertificate(ctx, connection.BaseURL, checkErr); acceptErr != nil {
				return app.Connection{}, nil, acceptErr
			}

			connection.InsecureSkipTLSVerify = true
			info, sites, checkErr = session.checkLocal(ctx, connection)
		}

		if checkErr == nil {
			session.progressf("The controller answers: UniFi Network %s, %s.", info.ApplicationVersion, countSites(len(sites)))

			return connection, sites, nil
		}

		if source != keyAsked || !rejected(checkErr) || attempt >= maxAttempts {
			return app.Connection{}, nil, signInFailure(checkErr,
				fmt.Sprintf("The sign-in to the controller at %q failed.", connection.BaseURL),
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

// acceptCertificate decides what to do about a certificate that is not
// trusted. On the wizard the user may accept it for this controller; without
// a terminal the sign-in fails and names the flags that resolve it.
func (session *signIn) acceptCertificate(ctx context.Context, baseURL string, cause humane.Error) humane.Error {
	refusal := signInFailure(cause, fmt.Sprintf("The TLS certificate of the controller at %q is not trusted.", baseURL),
		"Consoles ship with a self-signed certificate. If this is your console, pass `--"+flagInsecure+"` to skip the verification for this controller.",
		"Better: export the console's certificate and pass it with `--"+flagCAFile+" <file.pem>`.",
		"If you did not expect this, check the address: someone may be intercepting the connection.")

	if !session.interactive() {
		return refusal
	}

	accepted, askErr := session.prompter.Confirm(ctx, support.ConfirmRequest{
		Title: questionInsecure,
		Description: []string{
			"The controller's TLS certificate is not trusted by this machine. That is normal for a console with its factory self-signed certificate.",
			"Continuing skips the verification for this controller only. To verify it instead, export the certificate and run `unifi login --local --" + flagCAFile + " <file.pem>`.",
		},
	})
	if askErr != nil {
		return askErr
	}

	if !accepted {
		return refusal
	}

	return nil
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

// countSites phrases a number of sites.
func countSites(count int) string {
	if count == 1 {
		return "1 site"
	}

	return fmt.Sprintf("%d sites", count)
}
