package uniRunner

import (
	"errors"
	"net/http"
	"time"
)

const (
	defaultTimeout          = 15 * time.Second
	defaultLogPath          = "./runner.log"
	defaultAuthScheme       = "Bearer"
	defaultMaxResponseBytes = int64(10 << 20) // 10 MiB
)

type runnerConfig struct {
	timeout           time.Duration
	logPath           string
	client            *http.Client
	defaultHeaders    http.Header
	defaultToken      string
	defaultAuthScheme string
	maxResponseBytes  int64
}

type requestConfig struct {
	headers     http.Header
	hasAuth     bool
	authToken   string
	authScheme  string
	disableAuth bool
}

func defaultRunnerConfig() runnerConfig {
	return runnerConfig{
		timeout:           defaultTimeout,
		logPath:           defaultLogPath,
		defaultHeaders:    make(http.Header),
		defaultAuthScheme: defaultAuthScheme,
		maxResponseBytes:  defaultMaxResponseBytes,
	}
}

func defaultRequestConfig() requestConfig {
	return requestConfig{
		headers: make(http.Header),
	}
}

// Option configures the runner instance.
type Option func(*runnerConfig) error

// RequestOption configures a single request.
type RequestOption func(*requestConfig) error

func WithTimeout(timeout time.Duration) Option {
	return func(cfg *runnerConfig) error {
		if timeout <= 0 {
			return errors.New("timeout must be greater than zero")
		}
		cfg.timeout = timeout
		return nil
	}
}

func WithLogPath(logPath string) Option {
	return func(cfg *runnerConfig) error {
		if logPath == "" {
			return errors.New("log path cannot be empty")
		}
		cfg.logPath = logPath
		return nil
	}
}

func WithHTTPClient(client *http.Client) Option {
	return func(cfg *runnerConfig) error {
		if client == nil {
			return errors.New("http client cannot be nil")
		}
		cfg.client = client
		return nil
	}
}

func WithDefaultHeader(key, value string) Option {
	return func(cfg *runnerConfig) error {
		if key == "" {
			return errors.New("header key cannot be empty")
		}
		cfg.defaultHeaders.Add(key, value)
		return nil
	}
}

func WithDefaultAuthToken(token string) Option {
	return func(cfg *runnerConfig) error {
		cfg.defaultToken = token
		cfg.defaultAuthScheme = defaultAuthScheme
		return nil
	}
}

func WithDefaultAuth(scheme, token string) Option {
	return func(cfg *runnerConfig) error {
		cfg.defaultToken = token
		cfg.defaultAuthScheme = scheme
		return nil
	}
}

func WithMaxResponseBytes(maxBytes int64) Option {
	return func(cfg *runnerConfig) error {
		if maxBytes < 0 {
			return errors.New("max response bytes cannot be negative")
		}
		cfg.maxResponseBytes = maxBytes
		return nil
	}
}

func WithHeader(key, value string) RequestOption {
	return func(cfg *requestConfig) error {
		if key == "" {
			return errors.New("header key cannot be empty")
		}
		cfg.headers.Add(key, value)
		return nil
	}
}

func WithContentType(contentType string) RequestOption {
	return WithHeader("Content-Type", contentType)
}

func WithAuthToken(token string) RequestOption {
	return func(cfg *requestConfig) error {
		cfg.hasAuth = true
		cfg.authToken = token
		cfg.authScheme = defaultAuthScheme
		cfg.disableAuth = false
		return nil
	}
}

func WithAuth(scheme, token string) RequestOption {
	return func(cfg *requestConfig) error {
		cfg.hasAuth = true
		cfg.authToken = token
		cfg.authScheme = scheme
		cfg.disableAuth = false
		return nil
	}
}

func WithoutAuth() RequestOption {
	return func(cfg *requestConfig) error {
		cfg.disableAuth = true
		cfg.hasAuth = false
		cfg.authToken = ""
		cfg.authScheme = ""
		return nil
	}
}
