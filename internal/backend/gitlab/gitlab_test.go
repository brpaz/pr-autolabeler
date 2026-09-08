package gitlab_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/brpaz/pr-autolabeler/internal/backend"
	"github.com/brpaz/pr-autolabeler/internal/backend/gitlab"
)

func TestPRFacts(t *testing.T) {
	diffsPage1 := make([]map[string]any, 100)
	for i := range diffsPage1 {
		path := fmt.Sprintf("file%d.go", i)
		diffsPage1[i] = map[string]any{"old_path": path, "new_path": path}
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/projects/acme%2Fwidget/merge_requests/42", func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "test-token", r.Header.Get("PRIVATE-TOKEN"))
		_ = json.NewEncoder(w).Encode(map[string]any{
			"title":         "feat: add widget",
			"source_branch": "feature/widget",
		})
	})
	mux.HandleFunc("/projects/acme%2Fwidget/merge_requests/42/diffs", func(w http.ResponseWriter, r *http.Request) {
		page := r.URL.Query().Get("page")
		switch page {
		case "1":
			_ = json.NewEncoder(w).Encode(diffsPage1)
		case "2":
			_ = json.NewEncoder(w).Encode([]map[string]any{
				{"old_path": "old/renamed.go", "new_path": "new/renamed.go", "renamed_file": true},
			})
		default:
			t.Fatalf("unexpected page %q", page)
		}
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	client := gitlab.New("test-token", gitlab.WithBaseURL(srv.URL))
	facts, err := client.PRFacts(context.Background(), backend.Ref{Owner: "acme", Repo: "widget", Number: 42})

	require.NoError(t, err)
	assert.Equal(t, "feat: add widget", facts.Title)
	assert.Equal(t, "feature/widget", facts.Branch)
	assert.Contains(t, facts.ChangedPaths, "new/renamed.go")
	assert.Contains(t, facts.ChangedPaths, "old/renamed.go")
	assert.Len(t, facts.ChangedPaths, 102) // 100 plain files + 2 sides of the rename
}

func TestCurrentLabels(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/projects/acme%2Fwidget/merge_requests/42", func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"title":         "feat: add widget",
			"source_branch": "feature/widget",
			"labels":        []string{"area:api", "priority:high"},
		})
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	client := gitlab.New("test-token", gitlab.WithBaseURL(srv.URL))
	names, err := client.CurrentLabels(context.Background(), backend.Ref{Owner: "acme", Repo: "widget", Number: 42})

	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"area:api", "priority:high"}, names)
}

func TestEnsureLabel_AlreadyExists(t *testing.T) {
	var createCalled bool
	mux := http.NewServeMux()
	mux.HandleFunc("/projects/acme%2Fwidget/labels", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			assert.Equal(t, "1", r.URL.Query().Get("page"))
			_ = json.NewEncoder(w).Encode([]map[string]any{
				{"name": "area:api", "color": "#1d76db"},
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

	client := gitlab.New("test-token", gitlab.WithBaseURL(srv.URL))
	err := client.EnsureLabel(context.Background(), backend.Ref{Owner: "acme", Repo: "widget", Number: 42},
		backend.Label{Name: "area:api"})

	require.NoError(t, err)
	assert.False(t, createCalled, "should not create a label that already exists")
}

func TestEnsureLabel_CreatesWhenMissing(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/projects/acme%2Fwidget/labels", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			_ = json.NewEncoder(w).Encode([]map[string]any{})
		case http.MethodPost:
			var body map[string]any
			require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
			assert.Equal(t, "area:api", body["name"])
			assert.Equal(t, "#1d76db", body["color"])
			w.WriteHeader(http.StatusCreated)
		default:
			t.Fatalf("unexpected method %q", r.Method)
		}
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	client := gitlab.New("test-token", gitlab.WithBaseURL(srv.URL))
	err := client.EnsureLabel(context.Background(), backend.Ref{Owner: "acme", Repo: "widget", Number: 42},
		backend.Label{Name: "area:api", Color: "1d76db"})

	require.NoError(t, err)
}

func TestSetLabels(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/projects/acme%2Fwidget/merge_requests/42", func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPut, r.Method)
		var body map[string]any
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		labels, _ := body["labels"].(string)
		assert.ElementsMatch(t, []string{"area:api", "type:feature"}, strings.Split(labels, ","))
		_ = json.NewEncoder(w).Encode(map[string]any{})
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	client := gitlab.New("test-token", gitlab.WithBaseURL(srv.URL))
	err := client.SetLabels(context.Background(), backend.Ref{Owner: "acme", Repo: "widget", Number: 42},
		[]string{"area:api", "type:feature"})

	require.NoError(t, err)
}

func TestSetLabels_Empty(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/projects/acme%2Fwidget/merge_requests/42", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		assert.Equal(t, "", body["labels"])
		_ = json.NewEncoder(w).Encode(map[string]any{})
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	client := gitlab.New("test-token", gitlab.WithBaseURL(srv.URL))
	err := client.SetLabels(context.Background(), backend.Ref{Owner: "acme", Repo: "widget", Number: 42}, nil)

	require.NoError(t, err)
}

func TestPRFacts_APIError(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/projects/acme%2Fwidget/merge_requests/42", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_ = json.NewEncoder(w).Encode(map[string]any{"message": "401 Unauthorized"})
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	client := gitlab.New("bad-token", gitlab.WithBaseURL(srv.URL))
	_, err := client.PRFacts(context.Background(), backend.Ref{Owner: "acme", Repo: "widget", Number: 42})

	assert.Error(t, err)
}
