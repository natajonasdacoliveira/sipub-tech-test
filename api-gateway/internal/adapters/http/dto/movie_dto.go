package dto

import "github.com/sipub-tech/sipub-tech-movies/api-gateway/internal/domain"

type MovieRequest struct {
	ID    int64  `json:"id" binding:"required"`
	Title string `json:"title" binding:"required"`
	Year  string `json:"year" binding:"required"`
}

type MovieResponse struct {
	ID    int64  `json:"id" example:"8"`
	Title string `json:"title" example:"Edison Kinetoscopic Record of a Sneeze (1894)"`
	Year  string `json:"year" example:"1894"`
}

type ListMoviesResponse struct {
	Movies     []MovieResponse `json:"movies"`
	NextCursor int64           `json:"next_cursor"`
}

func MovieToResponse(movie domain.Movie) MovieResponse {
	return MovieResponse{ID: movie.ID, Title: movie.Title, Year: movie.Year}
}

func MovieFromRequest(req MovieRequest) domain.Movie {
	return domain.Movie{ID: req.ID, Title: req.Title, Year: req.Year}
}
