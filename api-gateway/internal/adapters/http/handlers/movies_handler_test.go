package handlers

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/sipub-tech/sipub-tech-movies/api-gateway/internal/adapters/http/middleware"
	"github.com/sipub-tech/sipub-tech-movies/api-gateway/internal/domain"
	"github.com/sipub-tech/sipub-tech-movies/api-gateway/internal/ports"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestMoviesHandlerListAndGet(t *testing.T) {
	client := &fakeMoviesClient{movies: []domain.Movie{{ID: 8, Title: "Seeded", Year: "1894"}}}
	router := testRouter(client)

	resp := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v1/movies/", nil)
	req.Header.Set("X-Request-ID", "req-list")
	router.ServeHTTP(resp, req)
	require.Equal(t, http.StatusOK, resp.Code)
	require.Contains(t, resp.Body.String(), "Seeded")
	require.Equal(t, "req-list", client.lastRequestID)

	resp = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/v1/movies/8", nil)
	router.ServeHTTP(resp, req)
	require.Equal(t, http.StatusOK, resp.Code)
	require.Contains(t, resp.Body.String(), "Seeded")
}

func TestMoviesHandlerErrorMapping(t *testing.T) {
	tests := []struct {
		name   string
		err    error
		status int
		body   string
	}{
		{name: "missing movie", err: status.Error(codes.NotFound, "movie not found"), status: http.StatusNotFound, body: "movie not found"},
		{name: "duplicate movie", err: status.Error(codes.AlreadyExists, "movie already exists"), status: http.StatusConflict, body: "movie already exists"},
		{name: "service unavailable", err: status.Error(codes.Unavailable, "unavailable"), status: http.StatusServiceUnavailable, body: "movies service temporarily unavailable"},
		{name: "deadline exceeded", err: status.Error(codes.DeadlineExceeded, "deadline exceeded"), status: http.StatusGatewayTimeout, body: "deadline exceeded"},
		{name: "circuit open", err: ports.ErrCircuitOpen, status: http.StatusServiceUnavailable, body: "movies service temporarily unavailable"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := &fakeMoviesClient{err: tt.err}
			router := testRouter(client)
			resp := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, "/v1/movies/8", nil)
			router.ServeHTTP(resp, req)
			require.Equal(t, tt.status, resp.Code)
			require.Contains(t, resp.Body.String(), tt.body)
		})
	}
}

func TestMoviesHandlerPostValidationAndIdempotencyPropagation(t *testing.T) {
	client := &fakeMoviesClient{}
	router := testRouter(client)

	resp := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/movies/", bytes.NewBufferString(`{"id":0,"title":"","year":"26"}`))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(resp, req)
	require.Equal(t, http.StatusBadRequest, resp.Code)

	resp = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/v1/movies/", bytes.NewBufferString(`{"id":999999,"title":"Example Movie","year":"2026"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Request-ID", "req-create")
	req.Header.Set("Idempotency-Key", "create-999999")
	router.ServeHTTP(resp, req)
	require.Equal(t, http.StatusCreated, resp.Code)
	require.Equal(t, "req-create", client.lastRequestID)
	require.Equal(t, "create-999999", client.lastIdempotencyKey)
}

func TestMoviesHandlerAsyncPostReturnsAcceptedJob(t *testing.T) {
	client := &fakeMoviesClient{}
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(middleware.RequestID())
	handler := NewMoviesHandler(client, time.Second, time.Second, time.Second, "async")
	router.POST("/v1/movies/", handler.CreateMovie)

	resp := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/movies/", bytes.NewBufferString(`{"id":999999,"title":"Example Movie","year":"2026"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "create-999999")
	router.ServeHTTP(resp, req)

	require.Equal(t, http.StatusAccepted, resp.Code)
	require.Contains(t, resp.Body.String(), `"job_id":"job-create"`)
	require.Contains(t, resp.Body.String(), `"status":"PENDING"`)
	require.Equal(t, "create-999999", client.lastIdempotencyKey)
}

func TestMoviesHandlerDeleteMissingMapsNotFound(t *testing.T) {
	client := &fakeMoviesClient{err: status.Error(codes.NotFound, "movie not found")}
	router := testRouter(client)

	resp := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodDelete, "/v1/movies/99", nil)
	req.Header.Set("Idempotency-Key", "delete-99")
	router.ServeHTTP(resp, req)
	require.Equal(t, http.StatusNotFound, resp.Code)
	require.Contains(t, resp.Body.String(), "movie not found")
	require.Equal(t, "delete-99", client.lastIdempotencyKey)
}

func testRouter(client *fakeMoviesClient) *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(middleware.RequestID())
	handler := NewMoviesHandler(client, time.Second, time.Second, time.Second, "sync")
	router.GET("/v1/movies/", handler.ListMovies)
	router.GET("/v1/movies/:id", handler.GetMovie)
	router.POST("/v1/movies/", handler.CreateMovie)
	router.DELETE("/v1/movies/:id", handler.DeleteMovie)
	return router
}

type fakeMoviesClient struct {
	movies             []domain.Movie
	err                error
	lastRequestID      string
	lastIdempotencyKey string
}

func (f *fakeMoviesClient) ListMovies(ctx context.Context, requestID string, cursor int64, limit int) ([]domain.Movie, int64, error) {
	f.lastRequestID = requestID
	if f.err != nil {
		return nil, 0, f.err
	}
	if f.movies == nil {
		f.movies = []domain.Movie{{ID: 8, Title: "Seeded", Year: "1894"}}
	}
	return f.movies, 0, nil
}

func (f *fakeMoviesClient) GetMovie(ctx context.Context, id int64, requestID string) (domain.Movie, error) {
	f.lastRequestID = requestID
	if f.err != nil {
		return domain.Movie{}, f.err
	}
	for _, movie := range f.movies {
		if movie.ID == id {
			return movie, nil
		}
	}
	return domain.Movie{ID: id, Title: "Seeded", Year: "1894"}, nil
}

func (f *fakeMoviesClient) CreateMovie(ctx context.Context, movie domain.Movie, requestID string, idempotencyKey string) (domain.Movie, error) {
	f.lastRequestID = requestID
	f.lastIdempotencyKey = idempotencyKey
	if f.err != nil {
		return domain.Movie{}, f.err
	}
	return movie, nil
}

func (f *fakeMoviesClient) DeleteMovie(ctx context.Context, id int64, requestID string, idempotencyKey string) error {
	f.lastRequestID = requestID
	f.lastIdempotencyKey = idempotencyKey
	return f.err
}

func (f *fakeMoviesClient) SubmitCreateMovieJob(ctx context.Context, movie domain.Movie, requestID string, idempotencyKey string) (domain.Job, error) {
	f.lastRequestID = requestID
	f.lastIdempotencyKey = idempotencyKey
	if f.err != nil {
		return domain.Job{}, f.err
	}
	return domain.Job{ID: "job-create", Type: "CREATE_MOVIE", Status: "PENDING"}, nil
}

func (f *fakeMoviesClient) SubmitDeleteMovieJob(ctx context.Context, id int64, requestID string, idempotencyKey string) (domain.Job, error) {
	f.lastRequestID = requestID
	f.lastIdempotencyKey = idempotencyKey
	if f.err != nil {
		return domain.Job{}, f.err
	}
	return domain.Job{ID: "job-delete", Type: "DELETE_MOVIE", Status: "PENDING"}, nil
}

func (f *fakeMoviesClient) GetJob(ctx context.Context, id string, requestID string) (domain.Job, error) {
	return domain.Job{}, errors.New("not implemented")
}

func (f *fakeMoviesClient) Health(ctx context.Context) error { return f.err }
func (f *fakeMoviesClient) Close() error                     { return nil }
