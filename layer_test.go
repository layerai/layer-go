package layer_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/oapi-codegen/nullable"

	layer "github.com/layerai/layer-go"
	"github.com/layerai/layer-go/api"
)

var (
	workspace = uuid.MustParse("11111111-1111-1111-1111-111111111111")
	inference = uuid.MustParse("22222222-2222-2222-2222-222222222222")
	file      = uuid.MustParse("33333333-3333-3333-3333-333333333333")
)

// fakeLayer serves the parts of the API the helpers use, and a fake storage
// upload endpoint.
type fakeLayer struct {
	server *httptest.Server

	auth           atomic.Value
	idempotencyKey atomic.Value
	request        atomic.Value

	polls         atomic.Int32
	failRun       bool
	uploaded      atomic.Value
	uploadRequest atomic.Value
}

func newFake(t *testing.T) *fakeLayer {
	f := &fakeLayer{}
	mux := http.NewServeMux()

	mux.HandleFunc("POST /v2/workspaces/{ws}/inferences", func(w http.ResponseWriter, r *http.Request) {
		f.auth.Store(r.Header.Get("Authorization"))
		f.idempotencyKey.Store(r.Header.Get("Idempotency-Key"))
		body, _ := io.ReadAll(r.Body)
		f.request.Store(string(body))

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusAccepted)
		json.NewEncoder(w).Encode(map[string]any{
			"inference_id": inference, "status": "in_progress", "poll_interval_seconds": 0,
			"created_at": time.Now(), "base_model_id": "flux-dev",
			"reference_set_contributions": []any{}, "reference_sets_degraded": false, "expected_events": []any{},
		})
	})

	mux.HandleFunc("GET /v2/workspaces/{ws}/inferences/{id}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		run := map[string]any{"inference_id": inference, "status": "in_progress", "poll_interval_seconds": 0, "reference_set_contributions": []any{}, "reference_sets_degraded": false}

		if f.polls.Add(1) >= 2 {
			if f.failRun {
				run["status"], run["error"], run["error_code"] = "failed", "out of Creative Units", "INSUFFICIENT_BALANCE"
			} else {
				run["status"] = "complete"
				run["outputs"] = []map[string]any{{"file_id": file, "url": "https://media.app.layer.ai/f/1.png", "content_type": "image/png"}}
			}
		}
		json.NewEncoder(w).Encode(run)
	})

	mux.HandleFunc("POST /v2/workspaces/{ws}/inferences/{id}/cancel", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/problem+json")
		w.Header().Set("Retry-After", "7")
		w.WriteHeader(http.StatusTooManyRequests)
		w.Write([]byte(`{"type":"https://api.layer.ai/errors/RATE_LIMITED","title":"Too Many Requests","status":429,"detail":"slow down","error_code":"RATE_LIMITED"}`))
	})

	mux.HandleFunc("POST /v2/workspaces/{ws}/files/upload-url", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		f.uploadRequest.Store(string(body))

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(map[string]any{
			"file_id": file, "upload_url": f.server.URL + "/storage/start", "content_type": "image/png",
			"upload_headers": map[string]string{"x-goog-resumable": "start", "Content-Type": "image/png"},
		})
	})

	mux.HandleFunc("POST /storage/start", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-goog-resumable") != "start" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.Header().Set("Location", f.server.URL+"/storage/session")
		w.WriteHeader(http.StatusCreated)
	})

	mux.HandleFunc("PUT /storage/session", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		f.uploaded.Store(string(body))
		w.WriteHeader(http.StatusOK)
	})

	f.server = httptest.NewServer(mux)
	t.Cleanup(f.server.Close)

	return f
}

func (f *fakeLayer) client(t *testing.T, opts ...layer.Option) *layer.Client {
	t.Helper()

	opts = append([]layer.Option{layer.WithBaseURL(f.server.URL), layer.WithAPIKey("pat_test")}, opts...)
	c, err := layer.New(opts...)
	if err != nil {
		t.Fatal(err)
	}

	return c
}

func TestRunAndWait(t *testing.T) {
	f := newFake(t)
	c := f.client(t)
	ctx := context.Background()

	run, err := c.RunInference(ctx, workspace, api.ExecuteInferenceV2Request{
		Prompt:      nullable.NewNullableWithValue("a yeti"),
		BaseModelId: nullable.NewNullableWithValue("flux-dev"),
	}, layer.WithIdempotencyKey("key-1"))
	if err != nil {
		t.Fatal(err)
	}
	if run.InferenceId != inference {
		t.Errorf("inference id = %s", run.InferenceId)
	}

	if got := f.auth.Load(); got != "Bearer pat_test" {
		t.Errorf("Authorization = %q", got)
	}
	if got := f.idempotencyKey.Load(); got != "key-1" {
		t.Errorf("Idempotency-Key = %q", got)
	}

	// Unset fields are left out of the request, not sent as null.
	if got := f.request.Load().(string); strings.Contains(got, "null") || !strings.Contains(got, `"prompt":"a yeti"`) {
		t.Errorf("request body = %s", got)
	}

	done, err := c.WaitInference(ctx, workspace, run.InferenceId)
	if err != nil {
		t.Fatal(err)
	}
	outputs, _ := done.Outputs.Get()
	if len(outputs) != 1 || outputs[0].Url != "https://media.app.layer.ai/f/1.png" {
		t.Errorf("outputs = %+v", outputs)
	}
}

func TestWaitReportsAFailedRun(t *testing.T) {
	f := newFake(t)
	f.failRun = true

	_, err := f.client(t).WaitInference(context.Background(), workspace, inference)

	var runErr *layer.RunError
	if !errors.As(err, &runErr) || runErr.Code != "INSUFFICIENT_BALANCE" || runErr.Status != "failed" {
		t.Fatalf("err = %v", err)
	}
}

func TestErrorsCarryTheProblemDocument(t *testing.T) {
	f := newFake(t)

	err := f.client(t).CancelInference(context.Background(), workspace, inference)

	var apiErr *layer.Error
	if !errors.As(err, &apiErr) {
		t.Fatalf("err = %v", err)
	}
	if apiErr.Status != 429 || apiErr.ErrorCode != "RATE_LIMITED" || apiErr.RetryAfter != 7*time.Second || !apiErr.Retryable() {
		t.Errorf("error = %+v", apiErr)
	}
}

func TestUploadFile(t *testing.T) {
	f := newFake(t)

	id, err := f.client(t).UploadFile(context.Background(), workspace, "yeti.png", "image/png", 4, strings.NewReader("data"))
	if err != nil {
		t.Fatal(err)
	}
	if id != file || f.uploaded.Load() != "data" {
		t.Errorf("file id = %s, uploaded = %v", id, f.uploaded.Load())
	}
}

func TestUploadFileNamesItsHashAndProject(t *testing.T) {
	f := newFake(t)
	project := uuid.MustParse("44444444-4444-4444-4444-444444444444")
	sha256 := "3a6eb0790f39ac87c94f3856b2dd2c5d110e6811602261a9a923d3bb23adc8b7" // of "data"

	_, err := f.client(t).UploadFile(
		context.Background(), workspace, "yeti.png", "image/png", 4, strings.NewReader("data"),
		layer.WithSHA256(sha256), layer.WithProject(project),
	)
	if err != nil {
		t.Fatal(err)
	}

	var sent map[string]any
	if err := json.Unmarshal([]byte(f.uploadRequest.Load().(string)), &sent); err != nil {
		t.Fatal(err)
	}
	if sent["sha256"] != sha256 || sent["project_id"] != project.String() {
		t.Errorf("upload request = %v", sent)
	}
}

func TestUploadFileSendsNoHashOrProjectUnlessAsked(t *testing.T) {
	f := newFake(t)

	if _, err := f.client(t).UploadFile(context.Background(), workspace, "yeti.png", "image/png", 4, strings.NewReader("data")); err != nil {
		t.Fatal(err)
	}

	var sent map[string]any
	if err := json.Unmarshal([]byte(f.uploadRequest.Load().(string)), &sent); err != nil {
		t.Fatal(err)
	}
	if _, ok := sent["sha256"]; ok {
		t.Errorf("upload request = %v", sent)
	}
	if _, ok := sent["project_id"]; ok {
		t.Errorf("upload request = %v", sent)
	}
}

func TestAPIKeyRules(t *testing.T) {
	t.Setenv("LAYER_API_KEY", "")
	if _, err := layer.New(); err == nil {
		t.Error("New with no key should fail")
	}

	t.Setenv("LAYER_API_KEY", "pat_env")
	f := newFake(t)
	c, err := layer.New(layer.WithBaseURL(f.server.URL))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.RunInference(context.Background(), workspace, api.ExecuteInferenceV2Request{}); err != nil {
		t.Fatal(err)
	}
	if got := f.auth.Load(); got != "Bearer pat_env" {
		t.Errorf("Authorization from LAYER_API_KEY = %q", got)
	}

	c, _ = layer.New(layer.WithBaseURL(f.server.URL), layer.WithoutAPIKey())
	if _, err := c.RunInference(context.Background(), workspace, api.ExecuteInferenceV2Request{}); err != nil {
		t.Fatal(err)
	}
	if got := f.auth.Load(); got != "" {
		t.Errorf("WithoutAPIKey sent Authorization %q", got)
	}
}

func TestConflictsNameTheExistingObject(t *testing.T) {
	resp := &http.Response{StatusCode: http.StatusConflict, Header: http.Header{}}

	problem := func(body string) *layer.Error {
		t.Helper()

		var e *layer.Error
		if !errors.As(layer.CheckResponse(resp, []byte(body)), &e) {
			t.Fatalf("not a *layer.Error for %s", body)
		}

		return e
	}

	taken := problem(`{"status":409,"error_code":"EXTERNAL_REF_TAKEN","detail":"taken","existing_id":"2b6ee8d1-dffc-46f4-a5cf-aa49bb295caf"}`)
	if taken.ExistingID != "2b6ee8d1-dffc-46f4-a5cf-aa49bb295caf" || taken.Retryable() {
		t.Errorf("taken = %+v, retryable %v", taken, taken.Retryable())
	}

	running := problem(`{"status":409,"error_code":"IDEMPOTENT_REQUEST_IN_PROGRESS","detail":"running"}`)
	if !running.Retryable() {
		t.Errorf("an idempotent request still running is not retryable")
	}
}
