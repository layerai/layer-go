package layer

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/google/uuid"

	"github.com/layerai/layer-go/api"
)

// Upload is a started upload: the file's ID, and the storage session URL its
// content goes to with a PUT.
type Upload struct {
	FileID     uuid.UUID
	SessionURL string
}

// StartUpload reserves a file and opens a resumable upload session for it.
// PUT the content to SessionURL, then use FileID as a generation input.
// UploadFile does both; StartUpload is for callers that send the content
// themselves.
func (c *Client) StartUpload(ctx context.Context, workspaceID uuid.UUID, name, contentType string, size int64) (*Upload, error) {
	body := api.RequestUploadUrlRequest{ContentType: contentType, FileSizeBytes: int(size)}
	if name != "" {
		body.FileName.Set(name)
	}

	resp, err := c.API.RequestFileUploadUrlV2WithResponse(ctx, workspaceID, &api.RequestFileUploadUrlV2Params{}, body)
	if err != nil {
		return nil, err
	}
	if err := CheckResponse(resp.HTTPResponse, resp.Body); err != nil {
		return nil, err
	}
	if resp.JSON201 == nil {
		return nil, errors.New("layer: the upload URL response had no body")
	}

	target := resp.JSON201

	// The upload URL is signed with these headers, so they go exactly as given.
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target.UploadUrl, nil)
	if err != nil {
		return nil, err
	}
	for key, value := range target.UploadHeaders {
		req.Header.Set(key, value)
	}

	started, err := c.doer.Do(req)
	if err != nil {
		return nil, fmt.Errorf("layer: starting the upload: %w", err)
	}
	defer func() { _ = started.Body.Close() }()

	if started.StatusCode != http.StatusCreated && started.StatusCode != http.StatusOK {
		detail, _ := io.ReadAll(io.LimitReader(started.Body, 4<<10))
		return nil, fmt.Errorf("layer: starting the upload: storage returned %s: %s", started.Status, detail)
	}

	session := started.Header.Get("Location")
	if session == "" {
		return nil, errors.New("layer: starting the upload: storage returned no session URL")
	}

	return &Upload{FileID: target.FileId, SessionURL: session}, nil
}

// UploadFile uploads content and returns its file ID, ready to use as a
// generation input. size must be the content's exact length in bytes.
func (c *Client) UploadFile(ctx context.Context, workspaceID uuid.UUID, name, contentType string, size int64, content io.Reader) (uuid.UUID, error) {
	upload, err := c.StartUpload(ctx, workspaceID, name, contentType, size)
	if err != nil {
		return uuid.Nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPut, upload.SessionURL, content)
	if err != nil {
		return uuid.Nil, err
	}
	req.ContentLength = size
	req.Header.Set("Content-Type", contentType)

	resp, err := c.doer.Do(req)
	if err != nil {
		return uuid.Nil, fmt.Errorf("layer: uploading: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		detail, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<10))
		return uuid.Nil, fmt.Errorf("layer: uploading: storage returned %s: %s", resp.Status, detail)
	}

	return upload.FileID, nil
}
