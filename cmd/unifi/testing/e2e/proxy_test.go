//go:build e2e

package e2e_test

import (
	"crypto/tls"
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"strings"
	"sync"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// mockTransport reaches the mock controller without verifying its
// self-signed certificate. Only the suite's own helpers use it, never the
// binary under test.
func mockTransport() *http.Transport {
	return &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
	}
}

// requestCounter counts the requests a binary under test sends through a
// counting proxy.
type requestCounter struct {
	mutex sync.Mutex
	paths []string
}

// Count returns how many requests were seen.
func (counter *requestCounter) Count() int {
	counter.mutex.Lock()
	defer counter.mutex.Unlock()

	return len(counter.paths)
}

// Reset forgets the requests seen so far.
func (counter *requestCounter) Reset() {
	counter.mutex.Lock()
	defer counter.mutex.Unlock()

	counter.paths = nil
}

// Paths returns the requests seen, as "METHOD path".
func (counter *requestCounter) Paths() []string {
	counter.mutex.Lock()
	defer counter.mutex.Unlock()

	return append([]string{}, counter.paths...)
}

// countingProxy starts a plain HTTP reverse proxy in front of the mock
// controller that counts every request. The mock has no endpoint that
// reports request counts, and timing is no measure of caching, so the cache
// specs point the binary at this proxy and count exactly.
func countingProxy() (address string, counter *requestCounter) {
	GinkgoHelper()

	target, parseErr := url.Parse(shared.url)
	Expect(parseErr).NotTo(HaveOccurred())

	counter = &requestCounter{}

	proxy := httputil.NewSingleHostReverseProxy(target)
	proxy.Transport = mockTransport()

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		counter.mutex.Lock()
		counter.paths = append(counter.paths, request.Method+" "+request.URL.Path)
		counter.mutex.Unlock()

		proxy.ServeHTTP(writer, request)
	}))
	DeferCleanup(server.Close)

	return server.URL, counter
}

// otherCertificateProxy starts an HTTPS reverse proxy in front of the mock
// controller that presents a certificate of its own: the same controller,
// as it looks after its certificate was replaced.
func otherCertificateProxy() string {
	GinkgoHelper()

	target, parseErr := url.Parse(shared.url)
	Expect(parseErr).NotTo(HaveOccurred())

	proxy := httputil.NewSingleHostReverseProxy(target)
	proxy.Transport = mockTransport()

	server := httptest.NewTLSServer(proxy)
	DeferCleanup(server.Close)

	return server.URL
}

// accountKey is an API key of the demo UI account, as the mock cloud lists
// it.
type accountKey struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	ExpiresAt string `json:"expiresAt"`
}

// uiAccount is a signed-in session of the demo UI account on the mock cloud,
// used by the suite to see and to clean up what `unifi login --sso` creates.
type uiAccount struct {
	client *http.Client
}

// signInToUIAccount signs the suite itself in to the mock cloud.
func signInToUIAccount() *uiAccount {
	GinkgoHelper()

	jar, jarErr := cookiejar.New(nil)
	Expect(jarErr).NotTo(HaveOccurred())

	account := &uiAccount{client: &http.Client{Transport: mockTransport(), Jar: jar, Timeout: commandTimeout}}

	body := `{"user":"` + ssoUsername + `","password":"` + ssoPassword + `","token":"` + ssoOneTimeCode + `"}`

	response, postErr := account.client.Post(shared.cloudURL+"/api/sso/v1/login", "application/json", strings.NewReader(body))
	Expect(postErr).NotTo(HaveOccurred())

	defer response.Body.Close() //nolint:errcheck // nothing useful to do when closing a response body fails

	Expect(response.StatusCode).To(Equal(http.StatusOK), "the suite signs in to the mock cloud with the demo account")

	return account
}

// keys lists the API keys of the account.
func (account *uiAccount) keys() []accountKey {
	GinkgoHelper()

	response, getErr := account.client.Get(shared.cloudURL + "/v1/keys")
	Expect(getErr).NotTo(HaveOccurred())

	defer response.Body.Close() //nolint:errcheck // nothing useful to do when closing a response body fails

	Expect(response.StatusCode).To(Equal(http.StatusOK))

	listed := struct {
		Data []accountKey `json:"data"`
	}{}
	Expect(json.NewDecoder(response.Body).Decode(&listed)).To(Succeed())

	return listed.Data
}

// deleteKeysExcept deletes every key that is not in keep, so that a spec
// leaves the account as it found it.
func (account *uiAccount) deleteKeysExcept(keep []accountKey) {
	GinkgoHelper()

	kept := map[string]bool{}
	for _, key := range keep {
		kept[key.ID] = true
	}

	for _, key := range account.keys() {
		if kept[key.ID] {
			continue
		}

		request, requestErr := http.NewRequest(http.MethodDelete, shared.cloudURL+"/v1/keys/"+key.ID, nil)
		Expect(requestErr).NotTo(HaveOccurred())

		response, doErr := account.client.Do(request)
		Expect(doErr).NotTo(HaveOccurred())
		Expect(response.Body.Close()).To(Succeed())
	}
}

// keyNames returns the names of keys.
func keyNames(keys []accountKey) []string {
	names := make([]string, 0, len(keys))
	for _, key := range keys {
		names = append(names, key.Name)
	}

	return names
}
