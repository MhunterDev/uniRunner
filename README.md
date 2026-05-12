# uniRunner

`uniRunner` is a small HTTP/HTTPS API runner for GET and POST actions with:

- Timeout context on every request
- Request/response logging to `./runner.log` by default
- Token authentication support (runner default + per-request overrides)
- A response envelope that supports binary/text/JSON payloads safely

## Install

```bash
go get uniRunner
```

## Workflow

```go
runner, err := uniRunner.New("https://example.com")
if err != nil {
	// handle error
}
defer runner.Close()

result, err := runner.Get("path")
if err != nil {
	// handle error
}

result, err = runner.Post("path", []byte("data"))
if err != nil {
	// handle error
}
```

## Result

All successful transport calls return:

```go
type Result struct {
	StatusCode int
	Headers    http.Header
	Body       []byte
}
```

Non-2xx HTTP responses still return a `Result` with status, headers, and body.

## Configuration

Constructor options:

- `WithTimeout(duration)`
- `WithLogPath(path)`
- `WithHTTPClient(client)`
- `WithDefaultHeader(key, value)`
- `WithDefaultAuthToken(token)`
- `WithDefaultAuth(scheme, token)`
- `WithMaxResponseBytes(maxBytes)`

Request options:

- `WithHeader(key, value)`
- `WithContentType(contentType)`
- `WithAuthToken(token)`
- `WithAuth(scheme, token)`
- `WithoutAuth()`

## Logging

Every GET and POST action writes a log line with method, URL, status, duration, and payload sizes.
Authorization headers are redacted in logs.
