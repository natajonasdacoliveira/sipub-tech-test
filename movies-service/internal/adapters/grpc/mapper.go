package grpcadapter

import (
	"errors"

	moviespb "github.com/sipub-tech/sipub-tech-movies/gen/go/movies"
	"github.com/sipub-tech/sipub-tech-movies/movies-service/internal/domain"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func movieToProto(movie domain.Movie) *moviespb.Movie {
	return &moviespb.Movie{Id: movie.ID, Title: movie.Title, Year: movie.Year}
}

func moviesToProto(movies []domain.Movie) []*moviespb.Movie {
	pb := make([]*moviespb.Movie, len(movies))
	for i, m := range movies {
		pb[i] = movieToProto(m)
	}
	return pb
}

func jobToProto(job domain.Job) *moviespb.Job {
	return &moviespb.Job{
		Id:        job.ID,
		Type:      string(job.Type),
		Status:    string(job.Status),
		Attempts:  int32(job.Attempts),
		LastError: job.LastError,
	}
}

func toStatusError(err error) error {
	if err == nil {
		return nil
	}
	switch {
	case errors.Is(err, domain.ErrMovieNotFound), errors.Is(err, domain.ErrJobNotFound):
		return status.Error(codes.NotFound, err.Error())
	case errors.Is(err, domain.ErrMovieAlreadyExists):
		return status.Error(codes.AlreadyExists, err.Error())
	case errors.Is(err, domain.ErrInvalidMovie), errors.Is(err, domain.ErrInvalidID):
		return status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, domain.ErrIdempotencyConflict):
		return status.Error(codes.FailedPrecondition, err.Error())
	case errors.Is(err, domain.ErrJobInProgress):
		return status.Error(codes.Aborted, err.Error())
	default:
		return status.Error(codes.Internal, "internal failure")
	}
}
