package seed

import (
	"context"
	"encoding/json"
	"os"

	"github.com/sipub-tech/sipub-tech-movies/movies-service/internal/domain"
)

type JSONLoader struct {
	path string
}

func NewJSONLoader(path string) *JSONLoader {
	return &JSONLoader{path: path}
}

func (l *JSONLoader) Load(ctx context.Context) ([]domain.Movie, error) {
	data, err := os.ReadFile(l.path)
	if err != nil {
		return nil, err
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	default:
	}

	var movies []domain.Movie
	if err := json.Unmarshal(data, &movies); err != nil {
		return nil, err
	}
	for _, movie := range movies {
		if err := movie.Validate(); err != nil {
			return nil, err
		}
	}
	return movies, nil
}
