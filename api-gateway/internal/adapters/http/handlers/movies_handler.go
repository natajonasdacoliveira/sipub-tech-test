package handlers

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/sipub-tech/sipub-tech-movies/api-gateway/internal/adapters/http/dto"
	"github.com/sipub-tech/sipub-tech-movies/api-gateway/internal/adapters/http/middleware"
	"github.com/sipub-tech/sipub-tech-movies/api-gateway/internal/ports"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type MoviesHandler struct {
	client            ports.MoviesClient
	getMovieTimeout   time.Duration
	listMoviesTimeout time.Duration
	writeTimeout      time.Duration
	writeMode         string
}

func NewMoviesHandler(client ports.MoviesClient, getMovieTimeout time.Duration, listMoviesTimeout time.Duration, writeTimeout time.Duration, writeMode string) *MoviesHandler {
	return &MoviesHandler{client: client, getMovieTimeout: getMovieTimeout, listMoviesTimeout: listMoviesTimeout, writeTimeout: writeTimeout, writeMode: writeMode}
}

func (h *MoviesHandler) ListMovies(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), h.listMoviesTimeout)
	defer cancel()

	cursor, _ := strconv.ParseInt(c.Query("cursor"), 10, 64)
	limit := 20
	if l, err := strconv.Atoi(c.Query("limit")); err == nil && l > 0 && l <= 100 {
		limit = l
	}

	movies, nextCursor, err := h.client.ListMovies(ctx, requestID(c), cursor, limit)
	if err != nil {
		writeError(c, err)
		return
	}
	response := make([]dto.MovieResponse, 0, len(movies))
	for _, movie := range movies {
		response = append(response, dto.MovieToResponse(movie))
	}
	c.JSON(http.StatusOK, dto.ListMoviesResponse{Movies: response, NextCursor: nextCursor})
}

func (h *MoviesHandler) GetMovie(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), h.getMovieTimeout)
	defer cancel()

	movie, err := h.client.GetMovie(ctx, id, requestID(c))
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, dto.MovieToResponse(movie))
}

func (h *MoviesHandler) CreateMovie(c *gin.Context) {
	var req dto.MovieRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, dto.ErrorResponse{Error: "invalid movie"})
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), h.writeTimeout)
	defer cancel()

	key := idempotencyKey(c)
	if h.writeMode == "async" {
		job, err := h.client.SubmitCreateMovieJob(ctx, dto.MovieFromRequest(req), requestID(c), key)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusAccepted, dto.JobSubmissionResponse{JobID: job.ID, Status: job.Status})
		return
	}

	movie, err := h.client.CreateMovie(ctx, dto.MovieFromRequest(req), requestID(c), key)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusCreated, dto.MovieToResponse(movie))
}

func (h *MoviesHandler) DeleteMovie(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), h.writeTimeout)
	defer cancel()

	if h.writeMode == "async" {
		job, err := h.client.SubmitDeleteMovieJob(ctx, id, requestID(c), idempotencyKey(c))
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusAccepted, dto.JobSubmissionResponse{JobID: job.ID, Status: job.Status})
		return
	}

	if err := h.client.DeleteMovie(ctx, id, requestID(c), idempotencyKey(c)); err != nil {
		writeError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *MoviesHandler) GetJob(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), h.getMovieTimeout)
	defer cancel()

	job, err := h.client.GetJob(ctx, c.Param("id"), requestID(c))
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, dto.JobResponse{
		ID:        job.ID,
		Type:      job.Type,
		Status:    job.Status,
		Attempts:  job.Attempts,
		LastError: job.LastError,
	})
}

func parseID(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, dto.ErrorResponse{Error: "invalid movie id"})
		return 0, false
	}
	return id, true
}

func requestID(c *gin.Context) string {
	return c.GetString(middleware.RequestIDKey)
}

func idempotencyKey(c *gin.Context) string {
	key := c.GetHeader("Idempotency-Key")
	if key == "" {
		key = uuid.NewString()
		c.Header("Idempotency-Key", key)
	}
	return key
}

func writeError(c *gin.Context, err error) {
	if errors.Is(err, ports.ErrCircuitOpen) {
		c.JSON(http.StatusServiceUnavailable, dto.ErrorResponse{Error: ports.ErrCircuitOpen.Error()})
		return
	}
	if errors.Is(err, context.DeadlineExceeded) {
		c.JSON(http.StatusGatewayTimeout, dto.ErrorResponse{Error: "deadline exceeded"})
		return
	}

	code := status.Code(err)
	message := status.Convert(err).Message()
	if message == "" {
		message = "internal failure"
	}
	switch code {
	case codes.NotFound:
		c.JSON(http.StatusNotFound, dto.ErrorResponse{Error: message})
	case codes.AlreadyExists, codes.FailedPrecondition, codes.Aborted:
		c.JSON(http.StatusConflict, dto.ErrorResponse{Error: message})
	case codes.InvalidArgument:
		c.JSON(http.StatusBadRequest, dto.ErrorResponse{Error: message})
	case codes.DeadlineExceeded:
		c.JSON(http.StatusGatewayTimeout, dto.ErrorResponse{Error: "deadline exceeded"})
	case codes.Unavailable:
		c.JSON(http.StatusServiceUnavailable, dto.ErrorResponse{Error: "movies service temporarily unavailable"})
	default:
		c.JSON(http.StatusInternalServerError, dto.ErrorResponse{Error: "internal failure"})
	}
}
