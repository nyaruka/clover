package clover

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/nyaruka/clover/v26/models"
	"github.com/nyaruka/clover/v26/runtime"
	"github.com/stretchr/testify/assert"
)

func setUpTest(t *testing.T) *Server {
	cfg := runtime.NewDefaultConfig()
	cfg.DB = "postgres://clover_test:temba@postgres:5432/clover_test?sslmode=disable"
	cfg.Password = "sesame123"
	rt, err := runtime.NewRuntime(cfg)
	if err != nil {
		t.Fatalf("error creating runtime: %s", err)
	}
	server := NewServer(rt, http.Dir("static"))

	err = server.Start()
	if err != nil {
		t.Fatalf("error starting server: %s", err)
	}
	time.Sleep(10 * time.Millisecond)
	return server
}

func makeTestRequest(path string, method string, values url.Values, authenticate bool, assertStatus int, assertBody string) (err error) {
	url := "http://localhost:8060" + path
	var req *http.Request
	if values == nil {
		req, err = http.NewRequest(method, url, nil)
	} else {
		req, err = http.NewRequest(method, url, bytes.NewReader([]byte(values.Encode())))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}

	if err != nil {
		return err
	}

	if authenticate {
		req.SetBasicAuth("admin", "sesame123")
	}

	resp, err := http.DefaultClient.Do(req)

	if err == nil {
		rBody, err := io.ReadAll(resp.Body)
		if err != nil {
			return err
		}
		if resp.StatusCode != assertStatus {
			return fmt.Errorf("expected status: %d got %d: %s", assertStatus, resp.StatusCode, string(rBody))
		}
		if !strings.Contains(string(rBody), assertBody) {
			return fmt.Errorf("did not find: '%s' in response body: '%s'", assertBody, string(rBody))
		}
	}

	return err
}

const testConfig = `
[
	{
		"uuid": "5fb66333-7f8c-47aa-9aa5-bfee37b79b22",
		"name": "Nigeria",
		"country": "NE",
		"scheme": "tel",
		"channels": [
			{
				"uuid": "557d3353-6b89-441a-aee5-8c398fd7a61f",
				"name": "U-Report Nigeria",
				"url": "https://foobar",
				"keywords": [
					"one"
				]
			}
		]
	}
]`

func TestEndpoints(t *testing.T) {
	s := setUpTest(t)
	defer s.Stop()

	tcs := []struct {
		path         string
		method       string
		body         url.Values
		authenticate bool
		responseCode int
		responseText string
	}{
		{"/", http.MethodGet, nil, false, 200, "Dev"},
		{"/admin", http.MethodGet, nil, false, 401, "Unauthorized"},
		{"/admin", http.MethodGet, nil, true, 200, "Clover Configuration"},
		{"/admin", http.MethodPost, url.Values{"config": []string{"arst"}}, true, 200, "invalid character"},
		{"/admin", http.MethodPost, url.Values{"config": []string{testConfig}}, true, 200, "configuration saved"},
		{"/admin", http.MethodPost, url.Values{"config": []string{"[]"}}, true, 200, "configuration saved"},
		{"/vi/admin", http.MethodGet, nil, false, 401, "Unauthorized"},
		{"/vi/admin", http.MethodGet, nil, true, 200, "Clover Configuration"},
		{"/vi/admin", http.MethodPost, url.Values{"config": []string{"arst"}}, true, 200, "invalid character"},
		{"/vi/admin", http.MethodPost, url.Values{"config": []string{testConfig}}, true, 200, "configuration saved"},
		{"/vi/admin", http.MethodPost, url.Values{"config": []string{"[]"}}, true, 200, "configuration saved"},
		{"/foo", http.MethodGet, nil, false, 404, "not found"},
		{"/", http.MethodPost, nil, false, 405, "method not allowed"},
	}

	for i, tc := range tcs {
		err := makeTestRequest(tc.path, tc.method, tc.body, tc.authenticate, tc.responseCode, tc.responseText)
		assert.NoErrorf(t, err, "test %d: error making request", i)
	}
}

func TestStartFailsIfCantListen(t *testing.T) {
	s := setUpTest(t)
	defer s.Stop()

	// our port is already taken by the running server
	s2 := NewServer(s.rt, http.Dir("static"))
	assert.ErrorContains(t, s2.Start(), "address already in use")
}

func TestMapping(t *testing.T) {
	s := setUpTest(t)
	defer s.Stop()

	// set up our config, replacing our server with our test server
	err := makeTestRequest("/vi/admin", http.MethodPost, url.Values{"config": []string{testConfig}}, true, 200, "configuration saved")
	assert.NoError(t, err)

	tcs := []struct {
		path              string
		method            string
		assertStatus      int
		assertText        string
		assertInterchange string
		assertURN         string
		assertChannelUUID string
	}{
		{"/admin/5fb66333-7f8c-47aa-9aa5-bfee37b79b22/map", http.MethodDelete, 400, "missing", "5fb66333-7f8c-47aa-9aa5-bfee37b79b22", "tel:+12065551212", ""},
		{"/admin/5fb66333-7f8c-47aa-9aa5-bfee37b79b22/map?urn=tel:%2B12065551212", http.MethodDelete, 200, "removed", "5fb66333-7f8c-47aa-9aa5-bfee37b79b22", "tel:+12065551212", ""},
		{"/vi/admin/5fb66333-7f8c-47aa-9aa5-bfee37b79b22/map?urn=tel:%2B12065551212&channel=557d3353-6b89-441a-aee5-8c398fd7a61f", http.MethodPost, 200, "created", "5fb66333-7f8c-47aa-9aa5-bfee37b79b22", "tel:+12065551212", "557d3353-6b89-441a-aee5-8c398fd7a61f"},
		{"/vi/admin/5fb66333-7f8c-47aa-9aa5-bfee37b79b22/map?urn=tel:%2B12065551212", http.MethodPost, 400, "channel not found", "5fb66333-7f8c-47aa-9aa5-bfee37b79b22", "tel:+12065551212", "557d3353-6b89-441a-aee5-8c398fd7a61f"},
		{"/vi/admin/5fb66333-7f8c-47aa-9aa5-bfee37b79b22/map?urn=tel:%2B12065551212", http.MethodDelete, 200, "removed", "5fb66333-7f8c-47aa-9aa5-bfee37b79b22", "tel:+12065551212", ""},
	}

	for i, tc := range tcs {
		err := makeTestRequest(tc.path, tc.method, nil, true, tc.assertStatus, tc.assertText)
		assert.NoError(t, err, "test %d: error making request", i)

		interchange, err := models.GetInterchange(context.Background(), s.rt.DB, tc.assertInterchange)
		assert.NoError(t, err, "test %d: error looking up interchange", i)

		channel, err := models.GetChannelForURN(context.Background(), s.rt.DB, interchange, tc.assertURN)
		assert.NoError(t, err, "test %d: error looking up channel", i)

		if tc.assertChannelUUID == "" {
			assert.Nil(t, channel)
		} else {
			assert.Equal(t, tc.assertChannelUUID, channel.UUID)
		}
	}
}

type testLogHandler struct {
	records []slog.Record
}

func (h *testLogHandler) Enabled(context.Context, slog.Level) bool { return true }
func (h *testLogHandler) WithAttrs([]slog.Attr) slog.Handler       { return h }
func (h *testLogHandler) WithGroup(string) slog.Handler            { return h }
func (h *testLogHandler) Handle(_ context.Context, r slog.Record) error {
	h.records = append(h.records, r)
	return nil
}

func TestRecoverer(t *testing.T) {
	logs := &testLogHandler{}
	defer func(l *slog.Logger, w io.Writer, f int) {
		slog.SetDefault(l)
		log.SetOutput(w) // setting a custom default redirects the log package too
		log.SetFlags(f)
	}(slog.Default(), log.Writer(), log.Flags())
	slog.SetDefault(slog.New(logs))

	router := chi.NewRouter()
	router.Use(recoverer)
	router.Get("/boom", func(http.ResponseWriter, *http.Request) { panic("boom") })

	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/boom?x=1", nil))

	assert.Equal(t, http.StatusInternalServerError, w.Code)
	if assert.Len(t, logs.records, 1) {
		rec := logs.records[0]
		assert.Equal(t, slog.LevelError, rec.Level)

		attrs := map[string]any{}
		rec.Attrs(func(a slog.Attr) bool {
			attrs[a.Key] = a.Value.Any()
			return true
		})
		assert.Equal(t, "boom", attrs["panic"])
		assert.Equal(t, "/boom?x=1", attrs["url"])
		assert.Equal(t, "GET", attrs["method"])
		assert.Contains(t, attrs["stack"], "TestRecoverer")
	}

	// upgrade requests get no status written for them
	req := httptest.NewRequest(http.MethodGet, "/boom", nil)
	req.Header.Set("Connection", "Upgrade")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	assert.Equal(t, http.StatusOK, w.Code) // recorder's default, i.e. nothing written

	// aborted handlers are re-panicked for the server to deal with
	router.Get("/abort", func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) })
	assert.PanicsWithValue(t, http.ErrAbortHandler, func() {
		router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/abort", nil))
	})
}
