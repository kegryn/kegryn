package recordings

import (
	"fmt"
	"net/http"
	"path"
	"strings"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/pkg/apperror"
	"github.com/kegryn/kegryn/server/pkg/listquery"
)

func validateOrganizationID(id uuid.UUID) error {
	if id == uuid.Nil {
		return apperror.NewBadRequest("organization context required")
	}
	return nil
}

func validatePagination(offset, limit int32) error {
	if offset < 0 {
		return apperror.NewBadRequest("offset cannot be negative")
	}
	if limit < 1 || limit > 100 {
		return apperror.NewBadRequest("limit must be between 1 and 100")
	}
	return nil
}

func validateFilters(req ListRequest) error {
	if err := listquery.Enum(
		"status",
		req.Status,
		"reserved",
		"recording",
		"uploading",
		"completed",
		"failed",
	); err != nil {
		return err
	}
	if err := listquery.ID("call_id", req.CallID); err != nil {
		return err
	}
	return listquery.Range(req.From, req.To)
}

func recordingStoragePrefix(organizationID uuid.UUID) (string, error) {
	if organizationID == uuid.Nil {
		return "", fmt.Errorf("recording organization id is required")
	}
	return "organizations/" + organizationID.String() + "/recordings/", nil
}

func validateRecordingObjectKey(organizationID uuid.UUID, key string) error {
	prefix, err := recordingStoragePrefix(organizationID)
	if err != nil {
		return err
	}
	if key == "" || path.IsAbs(key) || path.Clean(key) != key {
		return fmt.Errorf("recording storage key is invalid")
	}
	if !strings.HasPrefix(key, prefix) || key == prefix {
		return fmt.Errorf("recording storage key is outside organization prefix")
	}
	return nil
}

func parseFilters(r *http.Request) (ListRequest, error) {
	p := listquery.Parser{Values: r.URL.Query()}
	page, err := listquery.ParsePage(p.Values, []string{"created_at", "status"}, "status", "call_id")
	if err != nil {
		return ListRequest{}, err
	}
	req := ListRequest{
		Page:   page,
		Status: p.Text("status"),
		CallID: p.UUID("call_id"),
	}
	return req, p.Err
}
