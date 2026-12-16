package layer

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/layerai/layer-go/api"
)

// RunOption configures RunInference.
type RunOption func(*api.ExecuteInferenceV2Params)

// WithIdempotencyKey makes a retry of the same request return the first run
// instead of starting (and paying for) another one. Use one key per logical
// run, and resend the same request with it.
func WithIdempotencyKey(key string) RunOption {
	return func(p *api.ExecuteInferenceV2Params) { p.IdempotencyKey = &key }
}

// RunInference starts an inference and returns at once. Wait for its outputs
// with WaitInference.
func (c *Client) RunInference(ctx context.Context, workspaceID uuid.UUID, req api.ExecuteInferenceV2Request, opts ...RunOption) (*api.ExecuteInferenceV2Output, error) {
	params := &api.ExecuteInferenceV2Params{}
	for _, opt := range opts {
		opt(params)
	}

	resp, err := c.API.ExecuteInferenceV2WithResponse(ctx, workspaceID, params, req)
	if err != nil {
		return nil, err
	}
	if err := CheckResponse(resp.HTTPResponse, resp.Body); err != nil {
		return nil, err
	}
	if resp.JSON202 == nil {
		return nil, errors.New("layer: the inference response had no body")
	}

	return resp.JSON202, nil
}

// GetInference returns an inference's status, and its outputs once complete.
func (c *Client) GetInference(ctx context.Context, workspaceID, inferenceID uuid.UUID) (*api.GetInferenceRunV2Output, error) {
	resp, err := c.API.GetInferenceRunV2WithResponse(ctx, workspaceID, inferenceID)
	if err != nil {
		return nil, err
	}
	if err := CheckResponse(resp.HTTPResponse, resp.Body); err != nil {
		return nil, err
	}
	if resp.JSON200 == nil {
		return nil, errors.New("layer: the inference response had no body")
	}

	return resp.JSON200, nil
}

// CancelInference cancels an inference that is still running.
func (c *Client) CancelInference(ctx context.Context, workspaceID, inferenceID uuid.UUID) error {
	resp, err := c.API.CancelInferenceV2WithResponse(ctx, workspaceID, inferenceID, &api.CancelInferenceV2Params{})
	if err != nil {
		return err
	}

	return CheckResponse(resp.HTTPResponse, resp.Body)
}

// Done reports whether an inference has finished, and returns a *RunError
// when it finished without outputs.
func Done(run *api.GetInferenceRunV2Output) (bool, error) {
	switch run.Status {
	case api.InferenceStatusInProgress:
		return false, nil
	case api.InferenceStatusComplete:
		return true, nil
	}

	message, _ := run.Error.Get()
	code, _ := run.ErrorCode.Get()

	return true, &RunError{Status: string(run.Status), Code: code, Message: message}
}

// WaitInference polls an inference, at the interval the API suggests, until
// it finishes. It returns the completed run, or a *RunError.
func (c *Client) WaitInference(ctx context.Context, workspaceID, inferenceID uuid.UUID) (*api.GetInferenceRunV2Output, error) {
	for {
		run, err := c.GetInference(ctx, workspaceID, inferenceID)
		if err != nil {
			return nil, err
		}

		if done, err := Done(run); done {
			return run, err
		}

		wait := 2 * time.Second
		if seconds, err := run.PollIntervalSeconds.Get(); err == nil && seconds > 0 {
			wait = time.Duration(seconds) * time.Second
		}

		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, ctx.Err()
		case <-timer.C:
		}
	}
}
