package client

import (
	"bytes"
	"context"
	"log/slog"
	"mime/multipart"
	"net/http"

	"github.com/Ararat25/fizbuild/internal/platform/httpx"
)

const fileFieldName = "file"

// newFileRequest собирает multipart-запрос с одним файлом для Store или Analyze.
func newFileRequest(ctx context.Context, method, targetURL string, data []byte) (*http.Request, error) {
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile(fileFieldName, "upload.bin")
	if err != nil {
		return nil, err
	}
	if _, err := part.Write(data); err != nil {
		return nil, err
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, method, targetURL, &body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
	setRequestID(ctx, req)
	return req, nil
}

func newRequest(ctx context.Context, method, targetURL string) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, method, targetURL, nil)
	if err != nil {
		return nil, err
	}
	setRequestID(ctx, req)
	return req, nil
}

func setRequestID(ctx context.Context, req *http.Request) {
	if id := httpx.RequestIDFromContext(ctx); id != "" {
		req.Header.Set("X-Request-ID", id)
	}
}

func closeBody(logger *slog.Logger, resp *http.Response) {
	if err := resp.Body.Close(); err != nil && logger != nil {
		logger.Warn("close response body", "err", err)
	}
}
