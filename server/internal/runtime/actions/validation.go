package actions

import (
	"bytes"
	"encoding/json"
	"errors"
	"math"
	"net/url"
	"os"
	"regexp"
	"strings"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/runtime/authorization"
)

var namePattern = regexp.MustCompile(`^ext_[a-z][a-z0-9_]{0,47}$`)

func loadRegistry(path, region string) (map[key]connector, error) {
	catalog := make(map[key]connector)
	if path == "" {
		return catalog, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var items []connector
	if json.Unmarshal(data, &items) != nil || region == "" {
		return nil, errors.New("invalid action registry or missing data region")
	}
	for _, c := range items {
		u, err := url.Parse(c.URL)
		k := key{c.Organization, c.Name}
		_, duplicate := catalog[k]
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" ||
			c.Organization == uuid.Nil || !namePattern.MatchString(c.Name) || len(c.Description) < 1 || len(c.Description) > 512 ||
			c.Region != region || len(c.Secret) < 32 || duplicate {
			return nil, errors.New("invalid, out-of-region or duplicate action")
		}
		catalog[k] = c
	}
	return catalog, nil
}

func validRequest(r authorization.Request, digest []byte) bool {
	return r.Operation == "invoke" && r.Generation <= math.MaxInt64 && len(r.TaskID) <= 256 &&
		strings.TrimSpace(r.TaskID) != "" && bytes.Equal(r.ArgumentsDigest, digest)
}
