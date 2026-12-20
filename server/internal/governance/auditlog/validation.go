package auditlog

import (
	"net/http"

	"github.com/kegryn/kegryn/server/pkg/listquery"
)

func validateFilters(req ListRequest) error {
	if err := listquery.Enum("actor_type", req.ActorType, "user", "organization_token"); err != nil {
		return err
	}
	if err := listquery.ID("actor_id", req.ActorID); err != nil {
		return err
	}
	if err := listquery.ID("target_id", req.TargetID); err != nil {
		return err
	}
	return listquery.Range(req.From, req.To)
}

func parseFilters(r *http.Request) (ListRequest, error) {
	p := listquery.Parser{Values: r.URL.Query()}
	page, err := listquery.ParsePage(
		p.Values,
		[]string{"occurred_at", "action"},
		"action",
		"actor_type",
		"actor_id",
		"target_type",
		"target_id",
		"search",
	)
	if err != nil {
		return ListRequest{}, err
	}
	req := ListRequest{
		Page:       page,
		Action:     p.Text("action"),
		ActorType:  p.Text("actor_type"),
		ActorID:    p.UUID("actor_id"),
		TargetType: p.Text("target_type"),
		TargetID:   p.UUID("target_id"),
	}
	return req, p.Err
}
