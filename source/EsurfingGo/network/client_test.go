package network

import (
	"bytes"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type testState struct {
	clientID string
	algoID   string
	schoolID string
	domain   string
	area     string
}

func (s *testState) GetClientID() string { return s.clientID }
func (s *testState) GetAlgoID() string   { return s.algoID }
func (s *testState) GetSchoolID() string { return s.schoolID }
func (s *testState) GetDomain() string   { return s.domain }
func (s *testState) GetArea() string     { return s.area }
func (s *testState) SetArea(v string)    { s.area = v }
func (s *testState) SetSchoolID(v string) {
	s.schoolID = v
}
func (s *testState) SetDomain(v string) { s.domain = v }

func TestPostRedirectPreservesBody(t *testing.T) {
	state := &testState{
		clientID: "cid-test",
		algoID:   "00000000-0000-0000-0000-000000000000",
	}

	var server *httptest.Server
	mux := http.NewServeMux()
	mux.HandleFunc("/start", func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		_ = r.Body.Close()
		w.Header().Set("Location", server.URL+"/auth")
		w.WriteHeader(http.StatusFound)
	})

	var gotMethod string
	var gotBody string
	mux.HandleFunc("/auth", func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		body, _ := io.ReadAll(r.Body)
		_ = r.Body.Close()
		gotBody = string(body)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(body)
	})

	server = httptest.NewServer(mux)
	defer server.Close()

	client := NewHTTPClient(state)
	payload := "hello=world&x=1"

	respBody, err := Post(client, server.URL+"/start", payload, state, nil)
	if err != nil {
		t.Fatalf("Post returned error: %v", err)
	}
	if gotMethod != http.MethodPost {
		t.Fatalf("redirected request method = %q, want %q", gotMethod, http.MethodPost)
	}
	if gotBody != payload {
		t.Fatalf("redirected request body = %q, want %q", gotBody, payload)
	}
	if respBody != payload {
		t.Fatalf("Post response body = %q, want %q", respBody, payload)
	}
}

func TestPostOmitsPrivateDiagnostics(t *testing.T) {
	var output bytes.Buffer
	previous := log.Writer()
	log.SetOutput(&output)
	defer log.SetOutput(previous)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Private-Test", "test-only")
		w.WriteHeader(http.StatusForbidden)
		if r.URL.Path == "/body" {
			io.WriteString(w, "private-response")
		}
	}))
	defer server.Close()
	for _, path := range []string{"/body", "/empty"} {
		body, err := Post(server.Client(), server.URL+path+"?marker=private-url", "private-request", &testState{}, nil)
		if path == "/body" && (err != nil || body != "private-response") {
			t.Fatal("unexpected body handling")
		}
		if path == "/empty" && (err == nil || err.Error() != "HTTP 403; empty response") {
			t.Fatal("expected status without headers")
		}
	}
	if strings.Contains(output.String(), "private-") {
		t.Fatal("private diagnostic output")
	}
}

type redirectFixture struct {
	target string
	calls  int
}

func (f *redirectFixture) RoundTrip(r *http.Request) (*http.Response, error) {
	f.calls++
	if r.Body != nil {
		r.Body.Close()
	}
	return &http.Response{StatusCode: 307, Header: http.Header{"Location": []string{f.target}}, Body: http.NoBody, Request: r}, nil
}
func TestRejectSensitiveRedirect(t *testing.T) {
	for _, target := range []string{"https://other.invalid/", "//other.invalid/", "http://campus.invalid/", "https://campus.invalid:8443/", "https://user@campus.invalid/"} {
		f := &redirectFixture{target: target}
		state := &testState{}
		_, err := NewHTTPClient(state, f).Post("https://campus.invalid/", "text/plain", strings.NewReader("dummy"))
		if err == nil || f.calls != 1 {
			t.Errorf("target %s: calls=%d err=%v", target, f.calls, err)
		}
	}
}
