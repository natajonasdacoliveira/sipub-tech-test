package domain

type Job struct {
	ID        string
	Type      string
	Status    string
	Attempts  int
	LastError string
}
