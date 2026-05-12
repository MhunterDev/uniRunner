package uniRunner

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

var ErrResponseTooLarge = errors.New("response exceeded max allowed size")

// Runner executes HTTP and HTTPS API requests against a base URL.
type Runner struct {
	baseURL           *url.URL
	client            *http.Client
	timeout           time.Duration
	logger            *log.Logger
	logFile           *os.File
	defaultHeaders    http.Header
	defaultToken      string
	defaultAuthScheme string
	maxResponseBytes  int64
}

// Result captures an HTTP response in a transport-agnostic shape.
type Result struct {
	StatusCode int
	Headers    http.Header
	Body       []byte
}

// New creates a new Runner instance using the provided base URL.
func New(rawBaseURL string, opts ...Option) (*Runner, error) {
	if rawBaseURL == "" {
		return nil, errors.New("base URL cannot be empty")
	}

	parsedURL, err := url.Parse(rawBaseURL)
	if err != nil {
		return nil, fmt.Errorf("invalid base URL: %w", err)
	}

	if parsedURL.Scheme != "http" && parsedURL.Scheme != "https" {
		return nil, errors.New("base URL scheme must be http or https")
	}

	if parsedURL.Host == "" {
		return nil, errors.New("base URL host cannot be empty")
	}

	cfg := defaultRunnerConfig()
	for _, opt := range opts {
		if err := opt(&cfg); err != nil {
			return nil, err
		}
	}

	logger, file, err := initFileLogger(cfg.logPath)
	if err != nil {
		return nil, err
	}

	client := cfg.client
	if client == nil {
		client = &http.Client{}
	}

	parsedURL.Path = strings.TrimSuffix(parsedURL.Path, "/")

	return &Runner{
		baseURL:           parsedURL,
		client:            client,
		timeout:           cfg.timeout,
		logger:            logger,
		logFile:           file,
		defaultHeaders:    cfg.defaultHeaders.Clone(),
		defaultToken:      cfg.defaultToken,
		defaultAuthScheme: cfg.defaultAuthScheme,
		maxResponseBytes:  cfg.maxResponseBytes,
	}, nil
}

// Close closes the runner's log file.
func (r *Runner) Close() error {
	if r == nil || r.logFile == nil {
		return nil
	}
	return r.logFile.Close()
}

func (r *Runner) Get(path string, opts ...RequestOption) (*Result, error) {
	return r.doRequest(http.MethodGet, path, nil, opts...)
}

func (r *Runner) Post(path string, data []byte, opts ...RequestOption) (*Result, error) {
	return r.doRequest(http.MethodPost, path, data, opts...)
}

func (r *Runner) doRequest(method, requestPath string, payload []byte, opts ...RequestOption) (*Result, error) {
	requestCfg := defaultRequestConfig()
	for _, opt := range opts {
		if err := opt(&requestCfg); err != nil {
			return nil, err
		}
	}

	fullURL, err := r.buildURL(requestPath)
	if err != nil {
		return nil, err
	}

	ctx, cancel := context.WithTimeout(context.Background(), r.timeout)
	defer cancel()

	var bodyReader io.Reader
	if payload != nil {
		bodyReader = bytes.NewReader(payload)
	}

	req, err := http.NewRequestWithContext(ctx, method, fullURL, bodyReader)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	headers := r.defaultHeaders.Clone()
	for key, values := range requestCfg.headers {
		for _, value := range values {
			headers.Add(key, value)
		}
	}

	if method == http.MethodPost && headers.Get("Content-Type") == "" {
		headers.Set("Content-Type", "application/octet-stream")
	}

	for key, values := range headers {
		for _, value := range values {
			req.Header.Add(key, value)
		}
	}

	token, scheme, hasToken := r.authForRequest(requestCfg)
	if hasToken {
		if scheme != "" {
			req.Header.Set("Authorization", strings.TrimSpace(scheme+" "+token))
		} else {
			req.Header.Set("Authorization", token)
		}
	}

	started := time.Now()
	requestBytes := len(payload)

	resp, err := r.client.Do(req)
	if err != nil {
		r.logAction(method, fullURL, req.Header, 0, requestBytes, 0, started, err)
		return nil, err
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	readBody, readErr := r.readResponseBody(resp.Body)
	status := resp.StatusCode
	responseBytes := len(readBody)
	if readErr != nil {
		r.logAction(method, fullURL, req.Header, status, requestBytes, responseBytes, started, readErr)
		return nil, readErr
	}

	result := &Result{
		StatusCode: status,
		Headers:    resp.Header.Clone(),
		Body:       readBody,
	}

	r.logAction(method, fullURL, req.Header, status, requestBytes, responseBytes, started, nil)
	return result, nil
}

func (r *Runner) authForRequest(cfg requestConfig) (token, scheme string, hasToken bool) {
	if cfg.disableAuth {
		return "", "", false
	}

	if cfg.hasAuth {
		return cfg.authToken, cfg.authScheme, cfg.authToken != ""
	}

	if r.defaultToken == "" {
		return "", "", false
	}

	return r.defaultToken, r.defaultAuthScheme, true
}

func (r *Runner) readResponseBody(body io.Reader) ([]byte, error) {
	if r.maxResponseBytes <= 0 {
		responseBody, err := io.ReadAll(body)
		if err != nil {
			return nil, fmt.Errorf("read response body: %w", err)
		}
		return responseBody, nil
	}

	limitedReader := io.LimitReader(body, r.maxResponseBytes+1)
	responseBody, err := io.ReadAll(limitedReader)
	if err != nil {
		return nil, fmt.Errorf("read response body: %w", err)
	}

	if int64(len(responseBody)) > r.maxResponseBytes {
		return nil, ErrResponseTooLarge
	}

	return responseBody, nil
}

func (r *Runner) buildURL(requestPath string) (string, error) {
	if requestPath == "" {
		requestPath = "/"
	}

	relative, err := url.Parse(requestPath)
	if err != nil {
		return "", fmt.Errorf("invalid request path: %w", err)
	}

	if relative.IsAbs() {
		return "", errors.New("request path cannot be an absolute URL")
	}

	resolved := *r.baseURL
	if relative.Path != "" {
		basePath := strings.TrimSuffix(r.baseURL.Path, "/")
		nextPath := strings.TrimPrefix(relative.Path, "/")
		if basePath == "" {
			resolved.Path = "/" + nextPath
		} else if nextPath == "" {
			resolved.Path = basePath
		} else {
			resolved.Path = basePath + "/" + nextPath
		}
	}
	resolved.RawQuery = relative.RawQuery
	resolved.Fragment = relative.Fragment

	return resolved.String(), nil
}
