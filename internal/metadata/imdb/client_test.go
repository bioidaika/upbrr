// Copyright (c) 2025-2026, Audionut and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package imdb

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/autobrr/upbrr/pkg/api"
)

func TestPostGraphQLRegistersPersistedQueryOnCacheMiss(t *testing.T) {
	const query = `query TestOperation { title(id: "tt1234567") { id } }`

	queryHash := sha256.Sum256([]byte(query))
	expectedHash := hex.EncodeToString(queryHash[:])
	var requestCount atomic.Int32

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assertIMDbGraphQLHeaders(t, r)

		switch requestCount.Add(1) {
		case 1:
			if r.Method != http.MethodGet {
				t.Errorf("expected initial GET, got %s", r.Method)
			}
			params := r.URL.Query()
			if got := params.Get("operationName"); got != "TestOperation" {
				t.Errorf("unexpected operation name %q", got)
			}
			if got := params.Get("variables"); got != "{}" {
				t.Errorf("unexpected variables %q", got)
			}
			if got := params.Get("query"); got != "" {
				t.Errorf("initial request included query %q", got)
			}

			var extensions graphQLExtensions
			if err := json.Unmarshal([]byte(params.Get("extensions")), &extensions); err != nil {
				t.Errorf("decode extensions: %v", err)
			} else if extensions.PersistedQuery.Version != 1 || extensions.PersistedQuery.SHA256Hash != expectedHash {
				t.Errorf("unexpected persisted query %#v", extensions.PersistedQuery)
			}

			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"errors":[{"message":"PersistedQueryNotFound","extensions":{"code":"PERSISTED_QUERY_NOT_FOUND"}}]}`))
		case 2:
			if r.Method != http.MethodPost {
				t.Errorf("expected registration POST, got %s", r.Method)
			}

			var payload graphQLRequest
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				t.Errorf("decode request payload: %v", err)
			} else {
				if payload.OperationName != "TestOperation" {
					t.Errorf("unexpected operation name %q", payload.OperationName)
				}
				if payload.Query != query {
					t.Errorf("unexpected query %q", payload.Query)
				}
				if len(payload.Variables) != 0 {
					t.Errorf("unexpected variables %#v", payload.Variables)
				}
				if payload.Extensions.PersistedQuery.Version != 1 || payload.Extensions.PersistedQuery.SHA256Hash != expectedHash {
					t.Errorf("unexpected persisted query %#v", payload.Extensions.PersistedQuery)
				}
			}

			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"data":{"title":{"id":"tt1234567"}}}`))
		default:
			t.Errorf("unexpected extra request")
			http.Error(w, "unexpected request", http.StatusInternalServerError)
		}
	}))
	defer server.Close()

	logger := &imdbTestLogger{}
	client := NewClient(server.Client(), logger)
	client.baseURL = server.URL

	var response map[string]any
	if err := client.postGraphQL(context.Background(), "TestOperation", query, &response); err != nil {
		t.Fatalf("post GraphQL: %v", err)
	}
	if got := getString(response, "data", "title", "id"); got != "tt1234567" {
		t.Fatalf("unexpected title ID %q", got)
	}
	if got := requestCount.Load(); got != 2 {
		t.Fatalf("expected two requests, got %d", got)
	}
	if len(logger.debugMessages) != 1 ||
		logger.debugMessages[0] != "imdb: persisted query cache miss operation=TestOperation action=register" {
		t.Fatalf("unexpected debug messages %#v", logger.debugMessages)
	}
}

func TestPostGraphQLReturnsGraphQLErrors(t *testing.T) {
	var requestCount atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requestCount.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(
			`{"errors":[{"message":"request rejected","extensions":{"code":"GRAPHQL_VALIDATION_FAILED"}}]}`,
		))
	}))
	defer server.Close()

	client := NewClient(server.Client(), nil)
	client.baseURL = server.URL
	response := map[string]any{"sentinel": "unchanged"}

	err := client.postGraphQL(context.Background(), "TestOperation", "query TestOperation { title { id } }", &response)
	if err == nil {
		t.Fatal("expected GraphQL error")
	}
	const expected = "imdb: GraphQL error operation=TestOperation code=GRAPHQL_VALIDATION_FAILED message=request rejected"
	if err.Error() != expected {
		t.Fatalf("unexpected error %q", err)
	}
	if _, ok := response["errors"]; ok {
		t.Fatal("GraphQL error response populated target")
	}
	if response["sentinel"] != "unchanged" {
		t.Fatal("GraphQL error response changed target")
	}
	if got := requestCount.Load(); got != 1 {
		t.Fatalf("expected one request, got %d", got)
	}
}

func TestExecuteGraphQLRequestCapsHTTPErrorPreview(t *testing.T) {
	secret := "error-secret-value"
	body := append([]byte("token="+secret+"\n"), bytes.Repeat([]byte("X"), maxGraphQLErrorResponseSize*2)...)
	body = append(body, []byte("TAIL_SENTINEL")...)
	reader := &countingReader{reader: bytes.NewReader(body)}
	client := NewClient(&http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusBadGateway,
			Body:       io.NopCloser(reader),
			Header:     make(http.Header),
		}, nil
	})}, nil)

	_, err := client.executeGraphQLRequest(context.Background(), http.MethodGet, graphQLRequest{})
	if err == nil {
		t.Fatal("expected HTTP error")
	}
	message := err.Error()
	if !strings.Contains(message, "imdb: http 502:") || !strings.Contains(message, "token=[REDACTED]") {
		t.Fatalf("unexpected HTTP error summary")
	}
	if strings.Contains(message, secret) {
		t.Fatal("HTTP error leaked a secret")
	}
	if strings.Contains(message, "TAIL_SENTINEL") {
		t.Fatal("HTTP error included bytes beyond the preview limit")
	}
	if !strings.Contains(message, "[truncated]") {
		t.Fatal("HTTP error did not report truncation")
	}
	if len(message) > maxGraphQLErrorResponseSize+64 {
		t.Fatalf("HTTP error length %d exceeds bounded preview", len(message))
	}
	if reader.read != maxGraphQLErrorResponseSize+1 {
		t.Fatalf("HTTP error body bytes read got %d want %d", reader.read, maxGraphQLErrorResponseSize+1)
	}
}

func TestExecuteGraphQLRequestRetainsSuccessResponseLimit(t *testing.T) {
	t.Run("success body may exceed error preview limit", func(t *testing.T) {
		body := bytes.Repeat([]byte("S"), maxGraphQLErrorResponseSize+1)
		client := imdbClientWithResponse(http.StatusOK, bytes.NewReader(body))

		got, err := client.executeGraphQLRequest(context.Background(), http.MethodGet, graphQLRequest{})
		if err != nil {
			t.Fatalf("execute GraphQL request: %v", err)
		}
		if !bytes.Equal(got, body) {
			t.Fatalf("success response length got %d want %d", len(got), len(body))
		}
	})

	t.Run("success body remains capped at 32 MiB", func(t *testing.T) {
		body := io.LimitReader(repeatingByteReader('S'), maxGraphQLResponseSize+1)
		client := imdbClientWithResponse(http.StatusOK, body)

		_, err := client.executeGraphQLRequest(context.Background(), http.MethodGet, graphQLRequest{})
		if err == nil || err.Error() != fmt.Sprintf("imdb: GraphQL response exceeds %d bytes", maxGraphQLResponseSize) {
			t.Fatalf("unexpected oversized success response error: %v", err)
		}
	})
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return f(request)
}

type countingReader struct {
	reader io.Reader
	read   int
}

func (r *countingReader) Read(data []byte) (int, error) {
	n, err := r.reader.Read(data)
	r.read += n
	if err != nil {
		return n, fmt.Errorf("counting reader: %w", err)
	}
	return n, nil
}

type repeatingByteReader byte

func (r repeatingByteReader) Read(data []byte) (int, error) {
	for idx := range data {
		data[idx] = byte(r)
	}
	return len(data), nil
}

func imdbClientWithResponse(statusCode int, body io.Reader) *Client {
	return NewClient(&http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: statusCode,
			Body:       io.NopCloser(body),
			Header:     make(http.Header),
		}, nil
	})}, nil)
}

func assertIMDbGraphQLHeaders(t *testing.T, request *http.Request) {
	t.Helper()

	expected := map[string]string{
		"Accept":              "application/graphql+json, application/json",
		"Content-Type":        "application/json",
		"Origin":              imdbOrigin,
		"X-Imdb-Client-Name":  imdbClientName,
		"X-Imdb-User-Country": imdbUserCountry,
	}
	for name, want := range expected {
		if got := request.Header.Get(name); got != want {
			t.Errorf("header %s = %q, want %q", name, got, want)
		}
	}
}

type imdbTestLogger struct {
	api.NopLogger
	debugMessages []string
}

func (l *imdbTestLogger) Debugf(format string, args ...any) {
	l.debugMessages = append(l.debugMessages, fmt.Sprintf(format, args...))
}

func TestRankCandidates(t *testing.T) {
	results := []map[string]any{
		{
			"node": map[string]any{
				"title": map[string]any{
					"id":          "tt0000001",
					"titleText":   map[string]any{"text": "Example Title"},
					"releaseYear": map[string]any{"year": 2020},
					"titleType":   map[string]any{"text": "Movie"},
					"plot":        map[string]any{"plotText": map[string]any{"plainText": "Plot"}},
				},
			},
		},
		{
			"node": map[string]any{
				"title": map[string]any{
					"id":          "tt0000002",
					"titleText":   map[string]any{"text": "Other Title"},
					"releaseYear": map[string]any{"year": 2020},
					"titleType":   map[string]any{"text": "Movie"},
					"plot":        map[string]any{"plotText": map[string]any{"plainText": "Plot 2"}},
				},
			},
		},
	}
	candidates := rankCandidates(results, "Example Title", 2020)
	if len(candidates) == 0 {
		t.Fatalf("expected candidates")
	}
	if candidates[0].IMDbID != 1 {
		t.Fatalf("expected IMDbID 1, got %d", candidates[0].IMDbID)
	}
}
