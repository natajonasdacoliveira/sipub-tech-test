package grpcadapter

import (
	"context"

	moviespb "github.com/sipub-tech/sipub-tech-movies/gen/go/movies"
	"github.com/sipub-tech/sipub-tech-movies/movies-service/internal/application"
	"github.com/sipub-tech/sipub-tech-movies/movies-service/internal/domain"
)

type Server struct {
	moviespb.UnimplementedMoviesServiceServer
	service *application.Service
}

func NewServer(service *application.Service) *Server {
	return &Server{service: service}
}

func (s *Server) ListMovies(ctx context.Context, req *moviespb.ListMoviesRequest) (*moviespb.ListMoviesResponse, error) {
	movies, err := s.service.ListMovies(ctx)
	if err != nil {
		return nil, toStatusError(err)
	}
	response := &moviespb.ListMoviesResponse{Movies: make([]*moviespb.Movie, 0, len(movies))}
	for _, movie := range movies {
		response.Movies = append(response.Movies, movieToProto(movie))
	}
	return response, nil
}

func (s *Server) GetMovie(ctx context.Context, req *moviespb.GetMovieRequest) (*moviespb.MovieResponse, error) {
	movie, err := s.service.GetMovieByID(ctx, req.GetId())
	if err != nil {
		return nil, toStatusError(err)
	}
	return &moviespb.MovieResponse{Movie: movieToProto(movie)}, nil
}

func (s *Server) CreateMovie(ctx context.Context, req *moviespb.CreateMovieRequest) (*moviespb.MovieResponse, error) {
	movie := domain.Movie{ID: req.GetId(), Title: req.GetTitle(), Year: req.GetYear()}
	created, err := s.service.CreateMovie(ctx, movie, idempotencyKey(req.GetContext()))
	if err != nil {
		return nil, toStatusError(err)
	}
	return &moviespb.MovieResponse{Movie: movieToProto(created)}, nil
}

func (s *Server) DeleteMovie(ctx context.Context, req *moviespb.DeleteMovieRequest) (*moviespb.DeleteMovieResponse, error) {
	if err := s.service.DeleteMovie(ctx, req.GetId(), idempotencyKey(req.GetContext())); err != nil {
		return nil, toStatusError(err)
	}
	return &moviespb.DeleteMovieResponse{Deleted: true}, nil
}

func (s *Server) SubmitCreateMovie(ctx context.Context, req *moviespb.CreateMovieRequest) (*moviespb.JobResponse, error) {
	movie := domain.Movie{ID: req.GetId(), Title: req.GetTitle(), Year: req.GetYear()}
	job, err := s.service.SubmitCreateMovieJob(ctx, movie, idempotencyKey(req.GetContext()))
	if err != nil {
		return nil, toStatusError(err)
	}
	return &moviespb.JobResponse{Job: jobToProto(job)}, nil
}

func (s *Server) SubmitDeleteMovie(ctx context.Context, req *moviespb.DeleteMovieRequest) (*moviespb.JobResponse, error) {
	job, err := s.service.SubmitDeleteMovieJob(ctx, req.GetId(), idempotencyKey(req.GetContext()))
	if err != nil {
		return nil, toStatusError(err)
	}
	return &moviespb.JobResponse{Job: jobToProto(job)}, nil
}

func (s *Server) GetJob(ctx context.Context, req *moviespb.GetJobRequest) (*moviespb.JobResponse, error) {
	job, err := s.service.GetJob(ctx, req.GetId())
	if err != nil {
		return nil, toStatusError(err)
	}
	return &moviespb.JobResponse{Job: jobToProto(job)}, nil
}

func (s *Server) HealthCheck(ctx context.Context, req *moviespb.HealthCheckRequest) (*moviespb.HealthCheckResponse, error) {
	if err := s.service.Ready(ctx); err != nil {
		return nil, toStatusError(err)
	}
	return &moviespb.HealthCheckResponse{Status: "ok"}, nil
}

func idempotencyKey(ctx *moviespb.RequestContext) string {
	if ctx == nil {
		return ""
	}
	return ctx.GetIdempotencyKey()
}
