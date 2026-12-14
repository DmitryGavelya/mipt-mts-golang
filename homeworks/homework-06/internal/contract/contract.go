package contract

type Incident struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Service  string `json:"service"`
	Status   string `json:"status"`
	Assignee string `json:"assignee"`
	Version  uint64 `json:"version"`
}

type Error struct {
	Code    string
	Message string
}

func (e *Error) Error() string { return e.Message }
