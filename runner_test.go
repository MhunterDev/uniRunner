package uniRunner

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestGetHTTP(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Fatalf("unexpected method: %s", r.Method)
		}
		w.Header().Set("X-Test", "ok")
		_, _ = w.Write([]byte("hello"))
	}))
	defer server.Close()

	runner := mustNewRunner(t, server.URL)
	defer func() { _ = runner.Close() }()

	result, err := runner.Get("v1/ping")
	if err != nil {
		t.Fatalf("Get returned error: %v", err)
	}

	if result.StatusCode != http.StatusOK {
		t.Fatalf("status mismatch: got %d want %d", result.StatusCode, http.StatusOK)
	}

	if got := string(result.Body); got != "hello" {
		t.Fatalf("body mismatch: got %q want %q", got, "hello")
	}

	if got := result.Headers.Get("X-Test"); got != "ok" {
		t.Fatalf("header mismatch: got %q want %q", got, "ok")
	}
}

func TestPostHTTP(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Fatalf("unexpected method: %s", r.Method)
		}
		payload, _ := io.ReadAll(r.Body)
		_, _ = w.Write(append([]byte("echo:"), payload...))
	}))
	defer server.Close()

	runner := mustNewRunner(t, server.URL)
	defer func() { _ = runner.Close() }()

	result, err := runner.Post("v1/echo", []byte("abc"))
	if err != nil {
		t.Fatalf("Post returned error: %v", err)
	}

	if got := string(result.Body); got != "echo:abc" {
		t.Fatalf("body mismatch: got %q want %q", got, "echo:abc")
	}
}

func TestGetHTTPS(t *testing.T) {
	t.Parallel()

	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("secure"))
	}))
	defer server.Close()

	runner := mustNewRunner(t, server.URL, WithHTTPClient(server.Client()))
	defer func() { _ = runner.Close() }()

	result, err := runner.Get("secure")
	if err != nil {
		t.Fatalf("Get returned error: %v", err)
	}

	if got := string(result.Body); got != "secure" {
		t.Fatalf("body mismatch: got %q want %q", got, "secure")
	}
}

func TestTimeout(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(200 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	runner := mustNewRunner(t, server.URL, WithTimeout(50*time.Millisecond))
	defer func() { _ = runner.Close() }()

	_, err := runner.Get("slow")
	if err == nil {
		t.Fatal("expected timeout error")
	}
}

func TestAuthDefaultAndOverride(t *testing.T) {
	t.Parallel()

	var gotAuth string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	runner := mustNewRunner(t, server.URL, WithDefaultAuthToken("default-token"))
	defer func() { _ = runner.Close() }()

	_, err := runner.Get("a")
	if err != nil {
		t.Fatalf("Get returned error: %v", err)
	}
	if gotAuth != "Bearer default-token" {
		t.Fatalf("default auth mismatch: got %q", gotAuth)
	}

	_, err = runner.Get("b", WithAuthToken("request-token"))
	if err != nil {
		t.Fatalf("Get returned error: %v", err)
	}
	if gotAuth != "Bearer request-token" {
		t.Fatalf("override auth mismatch: got %q", gotAuth)
	}

	_, err = runner.Get("c", WithoutAuth())
	if err != nil {
		t.Fatalf("Get returned error: %v", err)
	}
	if gotAuth != "" {
		t.Fatalf("without auth mismatch: got %q", gotAuth)
	}
}

func TestNon2xxReturnsResult(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte("bad request"))
	}))
	defer server.Close()

	runner := mustNewRunner(t, server.URL)
	defer func() { _ = runner.Close() }()

	result, err := runner.Get("bad")
	if err != nil {
		t.Fatalf("Get returned unexpected error: %v", err)
	}

	if result.StatusCode != http.StatusBadRequest {
		t.Fatalf("status mismatch: got %d want %d", result.StatusCode, http.StatusBadRequest)
	}

	if string(result.Body) != "bad request" {
		t.Fatalf("body mismatch: got %q", string(result.Body))
	}
}

func TestResponseTooLarge(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("123456"))
	}))
	defer server.Close()

	runner := mustNewRunner(t, server.URL, WithMaxResponseBytes(4))
	defer func() { _ = runner.Close() }()

	_, err := runner.Get("limit")
	if !errors.Is(err, ErrResponseTooLarge) {
		t.Fatalf("expected ErrResponseTooLarge, got %v", err)
	}
}

func TestLoggingRedactsToken(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	logPath := filepath.Join(tmpDir, "runner.log")

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("ok"))
	}))
	defer server.Close()

	runner := mustNewRunner(t, server.URL, WithLogPath(logPath), WithDefaultAuthToken("super-secret"))

	_, err := runner.Get("log")
	if err != nil {
		t.Fatalf("Get returned error: %v", err)
	}

	if err := runner.Close(); err != nil {
		t.Fatalf("Close returned error: %v", err)
	}

	logBytes, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("read log file: %v", err)
	}

	logs := string(logBytes)
	if !strings.Contains(logs, "method=GET") {
		t.Fatalf("expected GET log line, got: %s", logs)
	}
	if !strings.Contains(logs, "<redacted>") {
		t.Fatalf("expected redacted auth, got: %s", logs)
	}
	if strings.Contains(logs, "super-secret") {
		t.Fatalf("found leaked token in logs: %s", logs)
	}
}

func mustNewRunner(t *testing.T, baseURL string, opts ...Option) *Runner {
	t.Helper()

	runner, err := New(baseURL, opts...)
	if err != nil {
		t.Fatalf("New returned error: %v", err)
	}

	return runner
}
