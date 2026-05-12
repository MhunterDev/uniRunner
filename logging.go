package uniRunner

import (
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
)

func initFileLogger(logPath string) (*log.Logger, *os.File, error) {
	file, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return nil, nil, fmt.Errorf("open log file: %w", err)
	}

	logger := log.New(file, "uniRunner ", log.LstdFlags|log.LUTC)
	return logger, file, nil
}

func redactHeaders(headers http.Header) http.Header {
	copyHeaders := headers.Clone()
	for key := range copyHeaders {
		if strings.EqualFold(key, "Authorization") || strings.EqualFold(key, "Proxy-Authorization") {
			copyHeaders.Set(key, "<redacted>")
		}
	}
	return copyHeaders
}

func (r *Runner) logAction(method, targetURL string, requestHeaders http.Header, status int, requestBytes, responseBytes int, started time.Time, err error) {
	duration := time.Since(started)
	redactedHeaders := redactHeaders(requestHeaders)
	if err != nil {
		r.logger.Printf("method=%s url=%s status=%d duration=%s request_bytes=%d response_bytes=%d headers=%v error=%q", method, targetURL, status, duration, requestBytes, responseBytes, redactedHeaders, err.Error())
		return
	}

	r.logger.Printf("method=%s url=%s status=%d duration=%s request_bytes=%d response_bytes=%d headers=%v", method, targetURL, status, duration, requestBytes, responseBytes, redactedHeaders)
}
