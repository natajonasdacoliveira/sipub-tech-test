package domain

import (
	"regexp"
	"strings"
)

var yearPattern = regexp.MustCompile(`^\d{4}$`)

type Movie struct {
	ID    int64
	Title string
	Year  string
}

func (m Movie) Validate() error {
	if m.ID <= 0 {
		return ErrInvalidID
	}
	if strings.TrimSpace(m.Title) == "" || !yearPattern.MatchString(m.Year) {
		return ErrInvalidMovie
	}
	return nil
}
