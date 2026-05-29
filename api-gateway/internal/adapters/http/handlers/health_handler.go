package handlers

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/sipub-tech/sipub-tech-movies/api-gateway/internal/adapters/http/dto"
	"github.com/sipub-tech/sipub-tech-movies/api-gateway/internal/ports"
)

type HealthHandler struct {
	client ports.MoviesClient
}

func NewHealthHandler(client ports.MoviesClient) *HealthHandler {
	return &HealthHandler{client: client}
}

func (h *HealthHandler) Index(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"service": "sipub-tech-movies-api",
		"status":  "ok",
		"routes": gin.H{
			"movies":  "/v1/movies/",
			"health":  "/health",
			"ready":   "/ready",
			"swagger": "/swagger/index.html",
		},
	})
}

func (h *HealthHandler) Health(c *gin.Context) {
	c.JSON(http.StatusOK, dto.HealthResponse{Status: "ok"})
}

func (h *HealthHandler) Ready(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), time.Second)
	defer cancel()
	if err := h.client.Health(ctx); err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, dto.HealthResponse{Status: "ok"})
}
