package client

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Ararat25/fizbuild/internal/gateway/domain"
)

// Store — HTTP-клиент сервиса Store.
type Store struct {
	baseURL string
	client  *http.Client
	logger  *slog.Logger
}

func NewStore(baseURL string, timeout time.Duration, logger *slog.Logger) *Store {
	return &Store{
		baseURL: strings.TrimRight(baseURL, "/"),
		client:  &http.Client{Timeout: timeout},
		logger:  logger,
	}
}

func (s *Store) Save(ctx context.Context, data []byte) (domain.Artifact, error) {
	req, err := newFileRequest(ctx, http.MethodPost, s.baseURL+"/artifacts", data)
	if err != nil {
		return domain.Artifact{}, fmt.Errorf("build save artifact request: %w", err)
	}

	resp, err := s.client.Do(req)
	if err != nil {
		return domain.Artifact{}, fmt.Errorf("save artifact: %w", errors.Join(domain.ErrStoreUnavailable, err))
	}
	defer closeBody(s.logger, resp)

	switch {
	case resp.StatusCode == http.StatusCreated:
		var body artifactResponse
		if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
			return domain.Artifact{}, fmt.Errorf("decode save artifact response: %w", errors.Join(domain.ErrStoreUnavailable, err))
		}
		return domain.Artifact{ID: body.ID, SizeBytes: body.SizeBytes, SHA256: body.SHA256}, nil
	case resp.StatusCode == http.StatusRequestEntityTooLarge:
		return domain.Artifact{}, fmt.Errorf("save artifact: %w", domain.ErrFileTooLarge)
	case resp.StatusCode >= http.StatusInternalServerError:
		return domain.Artifact{}, fmt.Errorf("save artifact: status %d: %w", resp.StatusCode, domain.ErrStoreUnavailable)
	default:
		return domain.Artifact{}, fmt.Errorf("save artifact: unexpected status %d", resp.StatusCode)
	}
}

func (s *Store) Fetch(ctx context.Context, artifactID string) ([]byte, error) {
	target := s.baseURL + "/artifacts/" + url.PathEscape(artifactID)
	req, err := newRequest(ctx, http.MethodGet, target)
	if err != nil {
		return nil, fmt.Errorf("build fetch artifact request: %w", err)
	}

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch artifact %q: %w", artifactID, errors.Join(domain.ErrStoreUnavailable, err))
	}
	defer closeBody(s.logger, resp)

	switch {
	case resp.StatusCode == http.StatusOK:
		data, err := io.ReadAll(resp.Body)
		if err != nil {
			return nil, fmt.Errorf("read artifact %q: %w", artifactID, errors.Join(domain.ErrStoreUnavailable, err))
		}
		return data, nil
	case resp.StatusCode == http.StatusNotFound:
		return nil, fmt.Errorf("fetch artifact %q: %w", artifactID, domain.ErrArtifactNotFound)
	case resp.StatusCode >= http.StatusInternalServerError:
		return nil, fmt.Errorf("fetch artifact %q: status %d: %w", artifactID, resp.StatusCode, domain.ErrStoreUnavailable)
	default:
		return nil, fmt.Errorf("fetch artifact %q: unexpected status %d", artifactID, resp.StatusCode)
	}
}

func (s *Store) Delete(ctx context.Context, artifactID string) error {
	target := s.baseURL + "/artifacts/" + url.PathEscape(artifactID)
	req, err := newRequest(ctx, http.MethodDelete, target)
	if err != nil {
		return fmt.Errorf("build delete artifact request: %w", err)
	}

	resp, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("delete artifact %q: %w", artifactID, errors.Join(domain.ErrStoreUnavailable, err))
	}
	defer closeBody(s.logger, resp)

	switch {
	case resp.StatusCode == http.StatusNoContent, resp.StatusCode == http.StatusNotFound:
		return nil
	case resp.StatusCode >= http.StatusInternalServerError:
		return fmt.Errorf("delete artifact %q: status %d: %w", artifactID, resp.StatusCode, domain.ErrStoreUnavailable)
	default:
		return fmt.Errorf("delete artifact %q: unexpected status %d", artifactID, resp.StatusCode)
	}
}

type artifactResponse struct {
	ID        string `json:"id"`
	SizeBytes int64  `json:"size_bytes"`
	SHA256    string `json:"sha256"`
}
