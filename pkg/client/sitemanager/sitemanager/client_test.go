package sitemanager_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	humane "github.com/sierrasoftworks/humane-errors-go"

	root "github.com/spechtlabs/unifi-cli/pkg/client/sitemanager"
	"github.com/spechtlabs/unifi-cli/pkg/client/sitemanager/sitemanager"
	"github.com/spechtlabs/unifi-cli/pkg/client/transport"
)

const testKey = "test-key"

const hostsPageOne = `{"data":[{"id":"host-1","hardwareId":"hw","type":"console","ipAddress":"203.0.113.1","owner":true,
"isBlocked":false,"lastConnectionStateChange":"2024-06-30T13:35:00Z",
"reportedState":{"hostname":"udm","name":"Home","version":"4.0.6","state":"connected","hardware":{"name":"UDM Pro","shortname":"UDMPRO"}},
"userData":{}}],"httpStatusCode":200,"traceId":"t","nextToken":"page-2"}`

const hostsPageTwo = `{"data":[{"id":"host-2","type":"network-server","ipAddress":"198.51.100.2","owner":false,
"lastConnectionStateChange":"not-a-time",
"reportedState":{"hostname":"self-hosted","name":"","version":"9.0.1","state":"disconnected","hardware":{"shortname":"SRV"}}},
{"id":"host-3","reportedState":null}],"httpStatusCode":200,"traceId":"t"}`

const metricsBody = `{"data":[{"metricType":"5m","hostId":"host-1","siteId":"site-1","periods":[
{"metricTime":"2024-06-30T13:35:00Z","data":{"wan":{"avgLatency":12,"maxLatency":20,"download_kbps":1500,"upload_kbps":250.5,"packetLoss":1.5,"uptime":99,"downtime":3,"ispName":"ISP","ispAsn":"1"}},"version":"4.0.6"},
{"metricTime":"broken","data":{"wan":{"avgLatency":1}}}]}]}`

// adviceText renders the error with the advice of its whole chain.
func adviceText(err humane.Error) string {
	return err.Display()
}

func TestConsolesFollowsPagination(t *testing.T) {
	t.Parallel()

	requests := []string{}
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		requests = append(requests, request.URL.RequestURI())

		if request.Header.Get("X-API-KEY") != testKey || request.Header.Get("Accept") != "application/json" ||
			request.Header.Get("User-Agent") != "agent/1" {
			http.Error(writer, `{"message":"bad headers"}`, http.StatusUnauthorized)

			return
		}

		if request.URL.Query().Get("nextToken") == "page-2" {
			_, _ = writer.Write([]byte(hostsPageTwo))

			return
		}

		_, _ = writer.Write([]byte(hostsPageOne))
	}))
	defer server.Close()

	client := sitemanager.New(testKey, sitemanager.WithBaseURL(server.URL+"/"), sitemanager.WithUserAgent("agent/1"),
		sitemanager.WithPageSize(1), sitemanager.WithHTTPClient(server.Client()))

	consoles, err := client.Consoles(context.Background())
	if err != nil {
		t.Fatalf("Consoles() error = %v", err)
	}

	if len(requests) != 2 || requests[0] != "/v1/hosts?pageSize=1" || requests[1] != "/v1/hosts?nextToken=page-2&pageSize=1" {
		t.Fatalf("requests = %v", requests)
	}

	cases := []struct {
		name     string
		index    int
		id       string
		wantName string
		model    string
		version  string
		online   bool
		owner    bool
		lastSeen time.Time
	}{
		{name: "full host", index: 0, id: "host-1", wantName: "Home", model: "UDM Pro", version: "4.0.6", online: true, owner: true, lastSeen: time.Date(2024, 6, 30, 13, 35, 0, 0, time.UTC)},
		{name: "hostname and shortname fallbacks", index: 1, id: "host-2", wantName: "self-hosted", model: "SRV", version: "9.0.1"},
		{name: "null reported state", index: 2, id: "host-3", wantName: "host-3"},
	}

	if len(consoles) != len(cases) {
		t.Fatalf("len(consoles) = %d, want %d", len(consoles), len(cases))
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := consoles[tc.index]
			if got.ID != tc.id || got.Name != tc.wantName || got.Model != tc.model || got.Version != tc.version ||
				got.Online != tc.online || got.Owner != tc.owner || !got.LastSeen.Equal(tc.lastSeen) {
				t.Errorf("console = %+v", got)
			}
		})
	}
}

func TestISPMetrics(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path != "/ea/isp-metrics/5m" || request.URL.Query().Get("duration") != "24h" {
			http.NotFound(writer, request)

			return
		}

		_, _ = writer.Write([]byte(metricsBody))
	}))
	defer server.Close()

	metrics, err := sitemanager.New(testKey, sitemanager.WithBaseURL(server.URL)).ISPMetrics(context.Background())
	if err != nil {
		t.Fatalf("ISPMetrics() error = %v", err)
	}

	if len(metrics) != 1 || metrics[0].ConsoleID != "host-1" || metrics[0].SiteID != "site-1" {
		t.Fatalf("metrics = %+v", metrics)
	}

	sampledAt := time.Date(2024, 6, 30, 13, 35, 0, 0, time.UTC)
	cases := []struct {
		name   string
		series int
		value  float64
	}{
		{name: "latency in milliseconds", series: 0, value: 12},
		{name: "download in bits per second", series: 1, value: 1_500_000},
		{name: "upload in bits per second", series: 2, value: 250_500},
		{name: "packet loss in percent", series: 3, value: 1.5},
		{name: "uptime in percent", series: 4, value: 99},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			all := metrics[0]
			got := [][]float64{
				{all.Latency[0].Value}, {all.Download[0].Value}, {all.Upload[0].Value},
				{all.PacketLoss[0].Value}, {all.Uptime[0].Value},
			}[tc.series][0]
			if got != tc.value {
				t.Errorf("value = %v, want %v", got, tc.value)
			}
		})
	}

	if len(metrics[0].Latency) != 1 || !metrics[0].Latency[0].Time.Equal(sampledAt) {
		t.Errorf("latency = %+v, want one sample at %v (the unparseable one skipped)", metrics[0].Latency, sampledAt)
	}
}

func TestStatusErrors(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		status     int
		body       string
		retryAfter string
		message    string
		advice     string
	}{
		{name: "unauthorized", status: 401, body: `{"message":"Invalid key","traceId":"abc"}`, message: "rejected the API key", advice: "unifi login --api-key"},
		{name: "forbidden", status: 403, body: `{}`, message: "not allowed", advice: "access to the console"},
		{name: "not found", status: 404, body: `not json`, message: "does not know", advice: "unifi consoles get"},
		{name: "rate limited with seconds", status: 429, retryAfter: "42", message: "rate limiting", advice: "Wait 42s before retrying"},
		{name: "rate limited with date", status: 429, retryAfter: "Wed, 21 Oct 2026 07:28:00 GMT", message: "rate limiting", advice: "Wait until Wed, 21 Oct 2026 07:28:00 GMT"},
		{name: "rate limited without header", status: 429, message: "rate limiting", advice: "Wait a minute"},
		{name: "server error", status: 502, message: "having trouble", advice: "status.ui.com"},
		{name: "other client error", status: 418, message: "refused the request", advice: "Update unifi-cli"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
				if tc.retryAfter != "" {
					writer.Header().Set("Retry-After", tc.retryAfter)
				}

				writer.WriteHeader(tc.status)
				_, _ = writer.Write([]byte(tc.body))
			}))
			defer server.Close()

			_, err := sitemanager.New(testKey, sitemanager.WithBaseURL(server.URL), sitemanager.WithRetryBackoff(time.Millisecond)).Consoles(context.Background())
			if err == nil {
				t.Fatal("Consoles() error = nil")
			}

			var statusError root.StatusError
			if !errors.As(err, &statusError) || statusError.StatusCode != tc.status {
				t.Fatalf("cause = %#v, want StatusError with status %d", statusError, tc.status)
			}

			if !strings.Contains(err.Display(), tc.message) {
				t.Errorf("Display() = %q, want it to contain %q", err.Display(), tc.message)
			}

			if !strings.Contains(adviceText(err), tc.advice) {
				t.Errorf("advice = %q, want it to contain %q", adviceText(err), tc.advice)
			}

			if strings.Contains(err.Display(), testKey) {
				t.Errorf("Display() leaks the API key: %q", err.Display())
			}
		})
	}
}

func TestStatusErrorCarriesMessageAndTrace(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		err  root.StatusError
		want string
	}{
		{name: "with message", err: root.StatusError{StatusCode: 401, Message: "Invalid key"}, want: "HTTP status 401: Invalid key"},
		{name: "without message", err: root.StatusError{StatusCode: 500}, want: "HTTP status 500."},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if !strings.Contains(tc.err.Error(), tc.want) {
				t.Errorf("Error() = %q, want it to contain %q", tc.err.Error(), tc.want)
			}
		})
	}
}

func TestRequestFailures(t *testing.T) {
	t.Parallel()

	closed := httptest.NewServer(http.NotFoundHandler())
	closed.Close()

	secure := httptest.NewTLSServer(http.NotFoundHandler())
	t.Cleanup(secure.Close)

	garbage := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		_, _ = writer.Write([]byte("<html>login</html>"))
	}))
	t.Cleanup(garbage.Close)

	slow := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, request *http.Request) {
		<-request.Context().Done()
	}))
	t.Cleanup(slow.Close)

	canceled, cancel := context.WithCancel(context.Background())
	cancel()

	cases := []struct {
		name    string
		ctx     context.Context
		client  *sitemanager.Client
		message string
		advice  string
	}{
		{name: "missing key", ctx: context.Background(), client: sitemanager.New("  "), message: "No Site Manager API key", advice: "UNIFI_API_KEY"},
		{name: "connection refused", ctx: context.Background(), client: sitemanager.New(testKey, sitemanager.WithBaseURL(closed.URL)), message: "could not be reached", advice: "internet connection"},
		{name: "untrusted certificate", ctx: context.Background(), client: sitemanager.New(testKey, sitemanager.WithBaseURL(secure.URL)), message: "TLS certificate", advice: "proxy"},
		{name: "not json", ctx: context.Background(), client: sitemanager.New(testKey, sitemanager.WithBaseURL(garbage.URL)), message: "does not understand", advice: "proxy login page"},
		{name: "invalid url", ctx: context.Background(), client: sitemanager.New(testKey, sitemanager.WithBaseURL("http://bad host")), message: "not a valid URL", advice: "cloud URL"},
		{name: "timeout", ctx: context.Background(), client: sitemanager.New(testKey, sitemanager.WithBaseURL(slow.URL), sitemanager.WithHTTPClient(&http.Client{Timeout: 50 * time.Millisecond})), message: "did not answer", advice: "retry"},
		{name: "canceled", ctx: canceled, client: sitemanager.New(testKey, sitemanager.WithBaseURL(slow.URL)), message: "canceled", advice: "again"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			_, consolesErr := tc.client.Consoles(tc.ctx)
			_, metricsErr := tc.client.ISPMetrics(tc.ctx)

			for _, err := range []humane.Error{consolesErr, metricsErr} {
				if err == nil {
					t.Fatal("error = nil")
				}

				if !strings.Contains(err.Display(), tc.message) {
					t.Errorf("Display() = %q, want it to contain %q", err.Display(), tc.message)
				}

				if !strings.Contains(adviceText(err), tc.advice) {
					t.Errorf("advice = %q, want it to contain %q", adviceText(err), tc.advice)
				}
			}
		})
	}
}

func TestConsolesStopsOnRepeatedToken(t *testing.T) {
	t.Parallel()

	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		calls++
		_, _ = writer.Write([]byte(`{"data":[],"nextToken":"same"}`))
	}))
	defer server.Close()

	consoles, err := sitemanager.New(testKey, sitemanager.WithBaseURL(server.URL)).Consoles(context.Background())
	if err != nil || len(consoles) != 0 || calls != 2 {
		t.Fatalf("Consoles() = %v, %v after %d calls; want empty, nil after 2", consoles, err, calls)
	}
}

func TestConnectorURL(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		options []sitemanager.Option
		id      string
		want    string
	}{
		{name: "default base", id: "abc", want: "https://api.ui.com/v1/connector/consoles/abc/proxy/network"},
		{name: "custom base with slash", options: []sitemanager.Option{sitemanager.WithBaseURL("http://localhost:8080/cloud/")}, id: "abc", want: "http://localhost:8080/cloud/v1/connector/consoles/abc/proxy/network"},
		{name: "escaped id", options: []sitemanager.Option{nil}, id: "a/b:c", want: "https://api.ui.com/v1/connector/consoles/a%2Fb:c/proxy/network"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := sitemanager.New(testKey, tc.options...).ConnectorURL(tc.id); got != tc.want {
				t.Errorf("ConnectorURL() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestRetriesIdempotentReads(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name         string
		statuses     []int
		retryAfter   string
		wantErr      string
		wantRequests int32
	}{
		{name: "rate limited with Retry-After, then answered", statuses: []int{429, 200}, retryAfter: "1", wantRequests: 2},
		{name: "bad gateway, then answered", statuses: []int{502, 200}, wantRequests: 2},
		{name: "unavailable twice, then answered", statuses: []int{503, 504, 200}, wantRequests: 3},
		{name: "gives up after four attempts", statuses: []int{502}, wantErr: "having trouble", wantRequests: 4},
		{name: "does not sit out a long Retry-After", statuses: []int{429, 200}, retryAfter: "600", wantErr: "Wait 10m0s", wantRequests: 1},
		{name: "does not retry a rejected key", statuses: []int{401, 200}, wantErr: "rejected the API key", wantRequests: 1},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			seen := &atomic.Int32{}
			server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
				status := tc.statuses[min(int(seen.Add(1)), len(tc.statuses))-1]

				if tc.retryAfter != "" {
					writer.Header().Set("Retry-After", tc.retryAfter)
				}

				writer.WriteHeader(status)
				_, _ = writer.Write([]byte(`{"data":[{"id":"host-1"}]}`))
			}))
			t.Cleanup(server.Close)

			client := sitemanager.New(testKey, sitemanager.WithBaseURL(server.URL), sitemanager.WithRetryBackoff(time.Millisecond))

			consoles, err := client.Consoles(context.Background())
			if seen.Load() != tc.wantRequests {
				t.Errorf("the server saw %d requests, want %d", seen.Load(), tc.wantRequests)
			}

			if tc.wantErr == "" {
				if err != nil || len(consoles) != 1 {
					t.Fatalf("Consoles() = %v, %v", consoles, err)
				}

				return
			}

			if err == nil || !strings.Contains(err.Display(), tc.wantErr) {
				t.Fatalf("Consoles() error = %v, want %q", err, tc.wantErr)
			}
		})
	}
}

func TestAPIKeyNeverFollowsARedirectToAnotherOrigin(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		httpClient *http.Client
	}{
		{name: "default HTTP client"},
		{name: "injected HTTP client", httpClient: &http.Client{}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			elsewhere := &atomic.Int32{}
			leaked := &atomic.Bool{}
			other := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, request *http.Request) {
				elsewhere.Add(1)
				leaked.Store(request.Header.Get("X-API-KEY") != "")
			}))
			t.Cleanup(other.Close)

			origin := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				http.Redirect(writer, request, other.URL+request.URL.Path, http.StatusFound)
			}))
			t.Cleanup(origin.Close)

			client := sitemanager.New(testKey, sitemanager.WithBaseURL(origin.URL), sitemanager.WithHTTPClient(tc.httpClient))

			_, consolesErr := client.Consoles(context.Background())
			_, metricsErr := client.ISPMetrics(context.Background())

			for _, err := range []humane.Error{consolesErr, metricsErr} {
				var redirectError *transport.RedirectError
				if err == nil || !errors.As(err, &redirectError) || redirectError.To != other.URL {
					t.Fatalf("error = %v, want a refused redirect to %s", err, other.URL)
				}

				if display := err.Display(); !strings.Contains(display, "The Site Manager API redirected the request to another origin") ||
					!strings.Contains(display, "only ever sent to the address it was configured for") || strings.Contains(display, testKey) {
					t.Errorf("Display() = %q", display)
				}
			}

			if elsewhere.Load() != 0 || leaked.Load() {
				t.Errorf("the other origin received %d requests (API key leaked: %v)", elsewhere.Load(), leaked.Load())
			}

			if tc.httpClient != nil && tc.httpClient.CheckRedirect != nil {
				t.Errorf("the injected HTTP client was changed")
			}
		})
	}
}

func TestFollowsRedirectsOnTheSameOrigin(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path != "/moved/v1/hosts" {
			http.Redirect(writer, request, "/moved"+request.URL.Path, http.StatusTemporaryRedirect)

			return
		}

		if request.Header.Get("X-API-KEY") != testKey {
			writer.WriteHeader(http.StatusUnauthorized)

			return
		}

		_, _ = writer.Write([]byte(`{"data":[{"id":"host-1"}]}`))
	}))
	t.Cleanup(server.Close)

	consoles, err := sitemanager.New(testKey, sitemanager.WithBaseURL(server.URL)).Consoles(context.Background())
	if err != nil || len(consoles) != 1 {
		t.Fatalf("Consoles() = %v, %v", consoles, err)
	}
}
