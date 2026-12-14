package incident

const (
	StatusOpen            = "OPEN"
	StatusInvestigating   = "INVESTIGATING"
	StatusResolved        = "RESOLVED"
	EventIncidentResolved = "incident.resolved"
)

type Error string

func (e Error) Error() string { return string(e) }

const (
	ErrInvalid            Error = "invalid incident"
	ErrNotFound           Error = "incident not found"
	ErrFailedPrecondition Error = "incident state does not allow operation"
)

type Incident struct {
	ID       string
	Title    string
	Service  string
	Status   string
	Assignee string
	Version  uint64
}

type Event struct {
	ID         string `json:"id"`
	Type       string `json:"type"`
	IncidentID string `json:"incident_id"`
	Title      string `json:"title"`
	Service    string `json:"service"`
	Version    uint64 `json:"version"`
}
