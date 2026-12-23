package listquery

import "time"

type Page struct {
	Limit, Offset int32
	From, To      *time.Time
	SortKey       string
	Search        *string
}

type Pagination struct {
	Limit   int32 `json:"limit"`
	Offset  int32 `json:"offset"`
	HasMore bool  `json:"has_more"`
}

type Result[T any] struct {
	Success    bool       `json:"success"    enum:"true"`
	Data       []T        `json:"data"                   nullable:"false"`
	Pagination Pagination `json:"pagination"`
}
