package forgejo_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/brpaz/pr-autolabeler/internal/backend"
	"github.com/brpaz/pr-autolabeler/internal/backend/forgejo"
)

func TestPRFacts(t *testing.T) {
	filesPage1 := make([]map[string]any, 50)
	for i := range filesPage1 {
		filesPage1[i] = map[string]any{"filename": fmt.Sprintf("file%d.go", i), "status": "modified"}
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/repos/acme/widget/pulls/42", func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "token test-token", r.Header.Get("Authorization"))
		_ = json.NewEncoder(w).Encode(map[string]any{
			"title": "feat: add widget",
			"draft": true,
			"head":  map[string]any{"ref": "feature/widget"},
		})
	})
	mux.HandleFunc("/api/v1/repos/acme/widget/pulls/42/files", func(w http.ResponseWriter, r *http.Request) {
		page := r.URL.Query().Get("page")
		switch page {
		case "1":
			_ = json.NewEncoder(w).Encode(filesPage1)
		case "2":
			_ = json.NewEncoder(w).Encode([]map[string]any{
				{"filename": "new/renamed.go", "previous_filename": "old/renamed.go", "status": "renamed"},
			})
		default:
			t.Fatalf("unexpected page %q", page)
		}
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	client := forgejo.New(srv.URL, "test-token")
	facts, err := client.PRFacts(context.Background(), backend.Ref{Owner: "acme", Repo: "widget", Number: 42})

	require.NoError(t, err)
	assert.Equal(t, "feat: add widget", facts.Title)
	assert.Equal(t, "feature/widget", facts.Branch)
	assert.Contains(t, facts.ChangedPaths, "new/renamed.go")
	assert.Contains(t, facts.ChangedPaths, "old/renamed.go")
	assert.Len(t, facts.ChangedPaths, 52) // 50 plain files + 2 sides of the rename
}

// TestNew_AcceptsBaseURLWithAPIPrefix verifies that a base URL already
// carrying the "/api/v1" suffix — the form Forgejo Actions exposes via
// FORGEJO_API_URL — isn't doubled up.
func TestNew_AcceptsBaseURLWithAPIPrefix(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/repos/acme/widget/issues/42/labels", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode([]map[string]any{})
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	client := forgejo.New(srv.URL+"/api/v1", "test-token")
	_, err := client.CurrentLabels(context.Background(), backend.Ref{Owner: "acme", Repo: "widget", Number: 42})

	require.NoError(t, err)
}

func TestCurrentLabels(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/repos/acme/widget/issues/42/labels", func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		_ = json.NewEncoder(w).Encode([]map[string]any{
			{"name": "area:api"},
			{"name": "priority:high"},
		})
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	client := forgejo.New(srv.URL, "test-token")
	names, err := client.CurrentLabels(context.Background(), backend.Ref{Owner: "acme", Repo: "widget", Number: 42})

	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"area:api", "priority:high"}, names)
}

func TestEnsureLabel_AlreadyExists(t *testing.T) {
	var createCalled bool
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/repos/acme/widget/labels", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			_ = json.NewEncoder(w).Encode([]map[string]any{
				{"name": "area:api", "color": "1d76db"},
				{"name": "priority:high", "color": "ff0000"},
			})
		case http.MethodPost:
			createCalled = true
			w.WriteHeader(http.StatusCreated)
		default:
			t.Fatalf("unexpected method %q", r.Method)
		}
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	client := forgejo.New(srv.URL, "test-token")
	err := client.EnsureLabel(context.Background(), backend.Ref{Owner: "acme", Repo: "widget", Number: 42},
		backend.Label{Name: "area:api"})

	require.NoError(t, err)
	assert.False(t, createCalled, "should not create a label that already exists")
}

func TestEnsureLabel_CreatesWhenMissing(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/repos/acme/widget/labels", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			_ = json.NewEncoder(w).Encode([]map[string]any{
				{"name": "priority:high", "color": "ff0000"},
			})
		case http.MethodPost:
			var body map[string]any
			require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
			assert.Equal(t, "area:api", body["name"])
			assert.Equal(t, "1d76db", body["color"])
			w.WriteHeader(http.StatusCreated)
		default:
			t.Fatalf("unexpected method %q", r.Method)
		}
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	client := forgejo.New(srv.URL, "test-token")
	err := client.EnsureLabel(context.Background(), backend.Ref{Owner: "acme", Repo: "widget", Number: 42},
		backend.Label{Name: "area:api", Color: "1d76db"})

	require.NoError(t, err)
}

func TestSetLabels(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/repos/acme/widget/issues/42/labels", func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPut, r.Method)
		var body map[string]any
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		assert.ElementsMatch(t, []any{"area:api", "type:feature"}, body["labels"])
		_ = json.NewEncoder(w).Encode([]map[string]any{})
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	client := forgejo.New(srv.URL, "test-token")
	err := client.SetLabels(context.Background(), backend.Ref{Owner: "acme", Repo: "widget", Number: 42},
		[]string{"area:api", "type:feature"})

	require.NoError(t, err)
}

func TestPRFacts_APIError(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/repos/acme/widget/pulls/42", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_ = json.NewEncoder(w).Encode(map[string]any{"message": "Bad credentials"})
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	client := forgejo.New(srv.URL, "bad-token")
	_, err := client.PRFacts(context.Background(), backend.Ref{Owner: "acme", Repo: "widget", Number: 42})

	assert.Error(t, err)
}
