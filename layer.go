// Package layer is the Go SDK for Layer's REST API: AI asset generation for
// games and brands.
//
//	client, err := layer.New() // reads LAYER_API_KEY
//	run, err := client.RunInference(ctx, workspaceID, api.ExecuteInferenceV2Request{
//		Prompt: nullable.NewNullableWithValue("a white yeti at a lantern festival"),
//	})
//	done, err := client.WaitInference(ctx, workspaceID, run.InferenceId)
//
// Every operation in the API reference is available as a method of the
// generated client (Client.API), with request and response types in package
// api, generated from Layer's OpenAPI schema. The helpers in this package cover the common
// flows: running and waiting on inferences, and uploading files.
package layer

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/layerai/layer-go/api"
)

// DefaultBaseURL is Layer's production API.
const DefaultBaseURL = "https://api.app.layer.ai/api"

// Version is this SDK's version, sent in the User-Agent.
const Version = "0.1.0" // x-release-please-version

// Client calls Layer's REST API.
type Client struct {
	// API is the generated client: every operation in Layer's REST API.
	API *api.ClientWithResponses

	baseURL string
	doer    api.HttpRequestDoer
}

type options struct {
	apiKey    string
	baseURL   string
	doer      api.HttpRequestDoer
	userAgent string
}

// Option configures a Client.
type Option func(*options)

// WithAPIKey sets the Personal Access Token (pat_...) the client sends. Without
// it, New reads LAYER_API_KEY. Create one in the app under Settings, Personal
// Access Tokens.
func WithAPIKey(key string) Option {
	return func(o *options) { o.apiKey = key }
}

// WithBaseURL points the client at another Layer stack.
func WithBaseURL(url string) Option {
	return func(o *options) { o.baseURL = strings.TrimRight(url, "/") }
}

// WithHTTPClient sets what sends requests: an *http.Client, or anything with
// its Do method, such as a transport that adds credentials itself.
func WithHTTPClient(doer api.HttpRequestDoer) Option {
	return func(o *options) { o.doer = doer }
}

// WithUserAgent prefixes the User-Agent with your application's name.
func WithUserAgent(product string) Option {
	return func(o *options) { o.userAgent = product }
}

// WithoutAPIKey sends no Authorization header, for an HTTP client that adds
// credentials itself. It also stops New from reading LAYER_API_KEY.
func WithoutAPIKey() Option {
	return func(o *options) { o.apiKey = noKey }
}

const noKey = "\x00none"

// New returns a client for Layer's REST API.
func New(opts ...Option) (*Client, error) {
	o := options{baseURL: DefaultBaseURL}
	for _, opt := range opts {
		opt(&o)
	}

	if o.apiKey == "" {
		o.apiKey = os.Getenv("LAYER_API_KEY")
	}
	if o.apiKey == "" {
		return nil, errors.New("layer: no API key: pass layer.WithAPIKey, set LAYER_API_KEY, or use layer.WithoutAPIKey with an HTTP client that authenticates")
	}
	if o.doer == nil {
		o.doer = &http.Client{Timeout: 2 * time.Minute}
	}

	userAgent := "layer-go/" + Version
	if o.userAgent != "" {
		userAgent = o.userAgent + " " + userAgent
	}

	editor := func(_ context.Context, req *http.Request) error {
		req.Header.Set("User-Agent", userAgent)
		if o.apiKey != noKey {
			req.Header.Set("Authorization", "Bearer "+o.apiKey)
		}
		return nil
	}

	generated, err := api.NewClientWithResponses(o.baseURL, api.WithHTTPClient(o.doer), api.WithRequestEditorFn(editor))
	if err != nil {
		return nil, fmt.Errorf("layer: %w", err)
	}

	return &Client{API: generated, baseURL: o.baseURL, doer: o.doer}, nil
}
