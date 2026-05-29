//go:build integration

package integration

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"os"
	"testing"
	"time"
)

type movieResponse struct {
	ID    int64  `json:"id"`
	Title string `json:"title"`
	Year  string `json:"year"`
}

type jobResponse struct {
	ID     string `json:"id"`
	JobID  string `json:"job_id"`
	Status string `json:"status"`
}

func TestAPIComposeSmoke(t *testing.T) {
	baseURL := getenv("BASE_URL", "http://localhost:8080")
	client := &http.Client{Timeout: 5 * time.Second}
	movieID := int64(910000 + rand.New(rand.NewSource(time.Now().UnixNano())).Intn(80000))

	requireStatus(t, client, http.MethodGet, baseURL+"/health", nil, nil, http.StatusOK)
	waitReady(t, client, baseURL)

	body := requireStatus(t, client, http.MethodGet, baseURL+"/v1/movies/", nil, nil, http.StatusOK)
	if !bytes.Contains(body, []byte(`"id":8`)) {
		t.Fatalf("expected seeded movie id 8 in /v1/movies/ response, got %s", string(body))
	}

	requireStatus(t, client, http.MethodGet, fmt.Sprintf("%s/v1/movies/8", baseURL), nil, nil, http.StatusOK)

	movie := movieResponse{ID: movieID, Title: "Integration Smoke Movie", Year: "2026"}
	createBody := mustJSON(t, movie)
	createHeaders := map[string]string{
		"Content-Type":    "application/json",
		"Idempotency-Key": fmt.Sprintf("integration-create-%d", movieID),
	}
	status, body := doRequest(t, client, http.MethodPost, baseURL+"/v1/movies/", createHeaders, createBody)
	switch status {
	case http.StatusCreated:
	case http.StatusAccepted:
		waitJobCompleted(t, client, baseURL, extractJobID(t, body))
	default:
		t.Fatalf("create movie: expected 201 or 202, got %d body=%s", status, string(body))
	}

	status, body = doRequest(t, client, http.MethodPost, baseURL+"/v1/movies/", createHeaders, createBody)
	if status != http.StatusCreated && status != http.StatusAccepted {
		t.Fatalf("repeated create: expected 201 or 202, got %d body=%s", status, string(body))
	}

	body = requireStatus(t, client, http.MethodGet, fmt.Sprintf("%s/v1/movies/%d", baseURL, movieID), nil, nil, http.StatusOK)
	var created movieResponse
	if err := json.Unmarshal(body, &created); err != nil {
		t.Fatalf("decode created movie: %v", err)
	}
	if created.ID != movieID || created.Title != movie.Title || created.Year != movie.Year {
		t.Fatalf("created movie mismatch: %+v", created)
	}

	deleteHeaders := map[string]string{"Idempotency-Key": fmt.Sprintf("integration-delete-%d", movieID)}
	status, body = doRequest(t, client, http.MethodDelete, fmt.Sprintf("%s/v1/movies/%d", baseURL, movieID), deleteHeaders, nil)
	switch status {
	case http.StatusNoContent:
	case http.StatusAccepted:
		waitJobCompleted(t, client, baseURL, extractJobID(t, body))
	default:
		t.Fatalf("delete movie: expected 204 or 202, got %d body=%s", status, string(body))
	}

	status, body = doRequest(t, client, http.MethodDelete, fmt.Sprintf("%s/v1/movies/%d", baseURL, movieID), deleteHeaders, nil)
	if status != http.StatusNoContent && status != http.StatusAccepted {
		t.Fatalf("repeated delete: expected 204 or 202, got %d body=%s", status, string(body))
	}

	requireStatus(t, client, http.MethodGet, fmt.Sprintf("%s/v1/movies/%d", baseURL, movieID), nil, nil, http.StatusNotFound)
}

func waitReady(t *testing.T, client *http.Client, baseURL string) {
	t.Helper()
	for i := 0; i < 60; i++ {
		status, _ := doRequest(t, client, http.MethodGet, baseURL+"/ready", nil, nil)
		if status == http.StatusOK {
			return
		}
		time.Sleep(time.Second)
	}
	t.Fatal("service did not become ready")
}

func waitJobCompleted(t *testing.T, client *http.Client, baseURL string, jobID string) {
	t.Helper()
	for i := 0; i < 30; i++ {
		body := requireStatus(t, client, http.MethodGet, fmt.Sprintf("%s/v1/jobs/%s", baseURL, jobID), nil, nil, http.StatusOK)
		var job jobResponse
		if err := json.Unmarshal(body, &job); err != nil {
			t.Fatalf("decode job response: %v", err)
		}
		if job.Status == "COMPLETED" {
			return
		}
		if job.Status == "FAILED" {
			t.Fatalf("job %s failed: %s", jobID, string(body))
		}
		time.Sleep(time.Second)
	}
	t.Fatalf("job %s did not complete in time", jobID)
}

func extractJobID(t *testing.T, body []byte) string {
	t.Helper()
	var job jobResponse
	if err := json.Unmarshal(body, &job); err != nil {
		t.Fatalf("decode job submission: %v", err)
	}
	if job.JobID == "" {
		t.Fatalf("job submission missing job_id: %s", string(body))
	}
	return job.JobID
}

func requireStatus(t *testing.T, client *http.Client, method string, url string, headers map[string]string, body []byte, expected int) []byte {
	t.Helper()
	status, responseBody := doRequest(t, client, method, url, headers, body)
	if status != expected {
		t.Fatalf("%s %s: expected %d, got %d body=%s", method, url, expected, status, string(responseBody))
	}
	return responseBody
}

func doRequest(t *testing.T, client *http.Client, method string, url string, headers map[string]string, body []byte) (int, []byte) {
	t.Helper()
	req, err := http.NewRequest(method, url, bytes.NewReader(body))
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, url, err)
	}
	defer resp.Body.Close()
	responseBody, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read response: %v", err)
	}
	return resp.StatusCode, responseBody
}

func mustJSON(t *testing.T, value any) []byte {
	t.Helper()
	body, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal json: %v", err)
	}
	return body
}

func getenv(key string, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
