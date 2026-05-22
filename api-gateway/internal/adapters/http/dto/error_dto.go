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

type JobSubmissionResponse struct {
	JobID  string `json:"job_id" example:"3ca0a9b2-f2b0-4de1-a5c2-2b17f276b71f"`
	Status string `json:"status" example:"PENDING"`
}
