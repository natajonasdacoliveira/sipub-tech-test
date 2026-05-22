package dto

type ErrorResponse struct {
	Error string `json:"error" example:"movie not found"`
}

type HealthResponse struct {
	Status string `json:"status" example:"ok"`
}

type JobResponse struct {
	ID        string `json:"id"`
	Type      string `json:"type"`
	Status    string `json:"status"`
	Attempts  int    `json:"attempts"`
	LastError string `json:"last_error,omitempty"`
}
