package grpcadapter

import (
	"context"
	"errors"
	"time"

	"github.com/sipub-tech/sipub-tech-movies/api-gateway/internal/domain"
	"github.com/sipub-tech/sipub-tech-movies/api-gateway/internal/ports"
	"github.com/sipub-tech/sipub-tech-movies/api-gateway/internal/resilience"
	moviespb "github.com/sipub-tech/sipub-tech-movies/gen/go/movies"
	"github.com/sony/gobreaker"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type MoviesClient struct {
	conn    *grpc.ClientConn
	client  moviespb.MoviesServiceClient
	breaker *gobreaker.CircuitBreaker
}

func NewMoviesClient(ctx context.Context, addr string) (*MoviesClient, error) {
	dialCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	conn, err := grpc.DialContext(dialCtx, addr, grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithBlock())
	if err != nil {
		return nil, err
	}
	return &MoviesClient{
		conn:    conn,
		client:  moviespb.NewMoviesServiceClient(conn),
		breaker: resilience.NewCircuitBreaker("movies-service"),
	}, nil
}

func (c *MoviesClient) Close() error {
	return c.conn.Close()
}

func (c *MoviesClient) ListMovies(ctx context.Context, requestID string, cursor int64, limit int) ([]domain.Movie, int64, error) {
	type listResult struct {
		movies     []domain.Movie
		nextCursor int64
	}
	result, err := c.execute(func() (any, error) {
		return withRetry(ctx, true, func(ctx context.Context) (listResult, error) {
			limitVal := int32(limit)
			if limit <= 0 {
				limitVal = 20
			}
			resp, err := c.client.ListMovies(withMetadata(ctx, requestID, ""), &moviespb.ListMoviesRequest{
				Context: &moviespb.RequestContext{RequestId: requestID},
				Cursor:  cursor,
				Limit:   limitVal,
			})
			if err != nil {
				return listResult{}, err
			}
			movies := make([]domain.Movie, 0, len(resp.GetMovies()))
			for _, movie := range resp.GetMovies() {
				movies = append(movies, protoToMovie(movie))
			}
			return listResult{movies: movies, nextCursor: resp.GetNextCursor()}, nil
		})
	})
	if err != nil {
		return nil, 0, err
	}
	res := result.(listResult)
	return res.movies, res.nextCursor, nil
}

func (c *MoviesClient) GetMovie(ctx context.Context, id int64, requestID string) (domain.Movie, error) {
	result, err := c.execute(func() (any, error) {
		return withRetry(ctx, true, func(ctx context.Context) (domain.Movie, error) {
			resp, err := c.client.GetMovie(withMetadata(ctx, requestID, ""), &moviespb.GetMovieRequest{
				Context: &moviespb.RequestContext{RequestId: requestID},
				Id:      id,
			})
			if err != nil {
				return domain.Movie{}, err
			}
			return protoToMovie(resp.GetMovie()), nil
		})
	})
	if err != nil {
		return domain.Movie{}, err
	}
	return result.(domain.Movie), nil
}

func (c *MoviesClient) CreateMovie(ctx context.Context, movie domain.Movie, requestID string, idempotencyKey string) (domain.Movie, error) {
	result, err := c.execute(func() (any, error) {
		return withRetry(ctx, idempotencyKey != "", func(ctx context.Context) (domain.Movie, error) {
			resp, err := c.client.CreateMovie(withMetadata(ctx, requestID, idempotencyKey), &moviespb.CreateMovieRequest{
				Context: &moviespb.RequestContext{RequestId: requestID, IdempotencyKey: idempotencyKey},
				Id:      movie.ID,
				Title:   movie.Title,
				Year:    movie.Year,
			})
			if err != nil {
				return domain.Movie{}, err
			}
			return protoToMovie(resp.GetMovie()), nil
		})
	})
	if err != nil {
		return domain.Movie{}, err
	}
	return result.(domain.Movie), nil
}

func (c *MoviesClient) DeleteMovie(ctx context.Context, id int64, requestID string, idempotencyKey string) error {
	_, err := c.execute(func() (any, error) {
		return withRetry(ctx, idempotencyKey != "", func(ctx context.Context) (struct{}, error) {
			_, err := c.client.DeleteMovie(withMetadata(ctx, requestID, idempotencyKey), &moviespb.DeleteMovieRequest{
				Context: &moviespb.RequestContext{RequestId: requestID, IdempotencyKey: idempotencyKey},
				Id:      id,
			})
			return struct{}{}, err
		})
	})
	return err
}

func (c *MoviesClient) SubmitCreateMovieJob(ctx context.Context, movie domain.Movie, requestID string, idempotencyKey string) (domain.Job, error) {
	result, err := c.execute(func() (any, error) {
		return withRetry(ctx, idempotencyKey != "", func(ctx context.Context) (domain.Job, error) {
			resp, err := c.client.SubmitCreateMovie(withMetadata(ctx, requestID, idempotencyKey), &moviespb.CreateMovieRequest{
				Context: &moviespb.RequestContext{RequestId: requestID, IdempotencyKey: idempotencyKey},
				Id:      movie.ID,
				Title:   movie.Title,
				Year:    movie.Year,
			})
			if err != nil {
				return domain.Job{}, err
			}
			return protoToJob(resp.GetJob()), nil
		})
	})
	if err != nil {
		return domain.Job{}, err
	}
	return result.(domain.Job), nil
}

func (c *MoviesClient) SubmitDeleteMovieJob(ctx context.Context, id int64, requestID string, idempotencyKey string) (domain.Job, error) {
	result, err := c.execute(func() (any, error) {
		return withRetry(ctx, idempotencyKey != "", func(ctx context.Context) (domain.Job, error) {
			resp, err := c.client.SubmitDeleteMovie(withMetadata(ctx, requestID, idempotencyKey), &moviespb.DeleteMovieRequest{
				Context: &moviespb.RequestContext{RequestId: requestID, IdempotencyKey: idempotencyKey},
				Id:      id,
			})
			if err != nil {
				return domain.Job{}, err
			}
			return protoToJob(resp.GetJob()), nil
		})
	})
	if err != nil {
		return domain.Job{}, err
	}
	return result.(domain.Job), nil
}

func (c *MoviesClient) GetJob(ctx context.Context, id string, requestID string) (domain.Job, error) {
	result, err := c.execute(func() (any, error) {
		return withRetry(ctx, true, func(ctx context.Context) (domain.Job, error) {
			resp, err := c.client.GetJob(withMetadata(ctx, requestID, ""), &moviespb.GetJobRequest{
				Context: &moviespb.RequestContext{RequestId: requestID},
				Id:      id,
			})
			if err != nil {
				return domain.Job{}, err
			}
			return protoToJob(resp.GetJob()), nil
		})
	})
	if err != nil {
		return domain.Job{}, err
	}
	return result.(domain.Job), nil
}

func (c *MoviesClient) Health(ctx context.Context) error {
	_, err := c.execute(func() (any, error) {
		return c.client.HealthCheck(ctx, &moviespb.HealthCheckRequest{})
	})
	return err
}

func (c *MoviesClient) execute(fn func() (any, error)) (any, error) {
	result, err := c.breaker.Execute(fn)
	if errors.Is(err, gobreaker.ErrOpenState) || errors.Is(err, gobreaker.ErrTooManyRequests) {
		return nil, ports.ErrCircuitOpen
	}
	return result, err
}

func protoToMovie(movie *moviespb.Movie) domain.Movie {
	if movie == nil {
		return domain.Movie{}
	}
	return domain.Movie{ID: movie.GetId(), Title: movie.GetTitle(), Year: movie.GetYear()}
}

func protoToJob(job *moviespb.Job) domain.Job {
	if job == nil {
		return domain.Job{}
	}
	return domain.Job{
		ID:        job.GetId(),
		Type:      job.GetType(),
		Status:    job.GetStatus(),
		Attempts:  int(job.GetAttempts()),
		LastError: job.GetLastError(),
	}
}
