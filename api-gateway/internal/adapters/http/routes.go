package httpadapter

import (
	"log/slog"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/sipub-tech/sipub-tech-movies/api-gateway/internal/adapters/http/handlers"
	"github.com/sipub-tech/sipub-tech-movies/api-gateway/internal/adapters/http/middleware"
	"github.com/sipub-tech/sipub-tech-movies/api-gateway/internal/config"
	_ "github.com/sipub-tech/sipub-tech-movies/api-gateway/internal/docs"
	"github.com/sipub-tech/sipub-tech-movies/api-gateway/internal/ports"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"
)

func NewRouter(cfg config.Config, moviesClient ports.MoviesClient, logger *slog.Logger) *gin.Engine {
	router := gin.New()

	middlewares := []gin.HandlerFunc{gin.Recovery(), middleware.RequestID(), middleware.Logging(logger)}
	if cfg.RateLimitEnabled {
		limiter := middleware.NewRateLimiter(cfg.RateLimitPerSec, cfg.RateLimitBurst)
		limiter.Cleanup(5 * time.Minute)
		middlewares = append(middlewares, middleware.RateLimit(limiter))
	}
	router.Use(middlewares...)

	movies := handlers.NewMoviesHandler(moviesClient, cfg.GetMovieTimeout, cfg.ListMoviesTimeout, cfg.WriteTimeout, cfg.WriteMode)
	health := handlers.NewHealthHandler(moviesClient)

	router.GET("/", health.Index)
	router.GET("/health", health.Health)
	router.GET("/ready", health.Ready)
	router.GET("/swagger/*any", ginSwagger.WrapHandler(swaggerFiles.Handler))

	v1 := router.Group("/v1")
	{
		v1.GET("/movies/", movies.ListMovies)
		v1.GET("/movies/:id", movies.GetMovie)
		v1.POST("/movies/", movies.CreateMovie)
		v1.DELETE("/movies/:id", movies.DeleteMovie)
		v1.GET("/jobs/:id", movies.GetJob)
	}

	return router
}
