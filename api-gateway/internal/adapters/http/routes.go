package httpadapter

import (
	"log/slog"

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
	router.Use(gin.Recovery(), middleware.RequestID(), middleware.Logging(logger))

	movies := handlers.NewMoviesHandler(moviesClient, cfg.GetMovieTimeout, cfg.ListMoviesTimeout, cfg.WriteTimeout, cfg.WriteMode)
	health := handlers.NewHealthHandler(moviesClient)

	router.GET("/", health.Index)
	router.GET("/health", health.Health)
	router.GET("/ready", health.Ready)
	router.GET("/swagger/*any", ginSwagger.WrapHandler(swaggerFiles.Handler))

	router.GET("/movies/", movies.ListMovies)
	router.GET("/movies/:id", movies.GetMovie)
	router.POST("/movies/", movies.CreateMovie)
	router.DELETE("/movies/:id", movies.DeleteMovie)
	router.GET("/jobs/:id", movies.GetJob)

	return router
}
