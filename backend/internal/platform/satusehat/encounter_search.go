package satusehat

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
)

const (
	maxEncounterPages       = 8
	maxEncounterResults     = 500
	maxEncounterPageBytes   = 1 << 20
	maxEncounterSearchBytes = 4 << 20
)

type searchPage struct {
	ResourceType string `json:"resourceType"`
	Type         string `json:"type"`
	Total        *int   `json:"total"`
	Link         []struct {
		Relation string `json:"relation"`
		URL      string `json:"url"`
	} `json:"link"`
	Entry []struct {
		Search   struct{ Mode string } `json:"search"`
		Resource json.RawMessage       `json:"resource"`
	} `json:"entry"`
}

type publicationSearch struct {
	total   int
	seenIDs map[string]bool
	match   EncounterOutcome
}

// Each entry is counted exactly once across all pages. Overlap, even for an
// unrelated visit, can hide a missing resource behind an apparently valid total.
func (s *publicationSearch) add(page searchPage, resourceType string, filters url.Values, wanted identifier, verify func(json.RawMessage) EncounterOutcome) bool {
	if page.ResourceType != "Bundle" || page.Type != "searchset" || page.Total == nil || *page.Total < 0 || *page.Total > maxEncounterResults {
		return false
	}
	if s.total >= 0 && s.total != *page.Total {
		return false
	}
	s.total = *page.Total
	if len(s.seenIDs)+len(page.Entry) > s.total {
		return false
	}
	for _, entry := range page.Entry {
		var r struct {
			ResourceType string       `json:"resourceType"`
			ID           string       `json:"id"`
			Subject      reference    `json:"subject"`
			Encounter    reference    `json:"encounter"`
			Identifier   []identifier `json:"identifier"`
		}
		if json.Unmarshal(entry.Resource, &r) != nil {
			return false
		}
		id := strings.ToLower(r.ID)
		if (entry.Search.Mode != "" && entry.Search.Mode != "match") || r.ResourceType != resourceType || r.Subject.Reference != "Patient/"+filters.Get("subject") ||
			(filters.Has("encounter") && r.Encounter.Reference != "Encounter/"+filters.Get("encounter")) ||
			!validUUID(id) || s.seenIDs[id] || len(r.Identifier) == 0 {
			return false
		}
		s.seenIDs[id] = true
		candidate := false
		for _, id := range r.Identifier {
			if id.System == "" || id.Value == "" {
				return false
			}
			if id == wanted {
				candidate = true
			}
		}
		if candidate {
			if s.match.Status != "not_found" {
				return false
			}
			s.match = verify(entry.Resource)
			if s.match.Status != "accepted" {
				return false
			}
		}
	}
	return true
}

var (
	pageDigits = regexp.MustCompile(`^[0-9]{1,8}$`)
	pageCursor = regexp.MustCompile(`^[A-Za-z0-9._~/+=-]+$`)
)

// Use the peer's continuation only when the target and the search context can
// be verified independently. Unknown filters, repeated keys and combinations of
// different cursor schemes could change the result set.
func searchContinuation(base *url.URL, raw string) (*url.URL, bool) {
	if len(raw) == 0 || len(raw) > 4096 || strings.ContainsAny(raw, "#\\") || strings.HasPrefix(raw, "//") {
		return nil, false
	}
	link, err := url.Parse(raw)
	if err != nil || link.User != nil || link.Opaque != "" || link.RawPath != "" {
		return nil, false
	}
	switch link.Path {
	case "", path.Base(base.Path), base.Path:
	default:
		return nil, false
	}
	target := base.ResolveReference(link)
	if target.Scheme != "https" || !strings.EqualFold(target.Host, base.Host) || target.Path != base.Path || target.Fragment != "" {
		return nil, false
	}
	query, err := url.ParseQuery(target.RawQuery)
	if err != nil {
		return nil, false
	}
	filters := base.Query()
	for key, original := range filters {
		if len(original) != 1 || query.Get(key) != original[0] {
			return nil, false
		}
	}
	position := 0
	for key, values := range query {
		if len(values) != 1 {
			return nil, false
		}
		if filters.Has(key) {
			continue
		}
		value := values[0]
		switch key {
		case "_count":
			n, err := strconv.Atoi(value)
			if !pageDigits.MatchString(value) || err != nil || n < 1 || n > maxEncounterResults {
				return nil, false
			}
		case "page", "_page", "offset", "_offset", "_getpagesoffset":
			if !pageDigits.MatchString(value) {
				return nil, false
			}
			position++
		case "cursor", "_cursor", "_page_token", "_getpages":
			if len(value) > 1024 || !pageCursor.MatchString(value) {
				return nil, false
			}
			position++
		default:
			return nil, false
		}
	}
	// A HAPI-style continuation pairs a search cursor with its offset.
	if query.Has("_getpages") && query.Has("_getpagesoffset") {
		position--
	}
	if position != 1 {
		return nil, false
	}
	return target, true
}

func nextSearchPage(base *url.URL, page searchPage, first bool) (*url.URL, bool) {
	var next *url.URL
	for _, link := range page.Link {
		switch link.Relation {
		case "previous", "prev":
			if first {
				return nil, false
			}
		case "next":
			if next != nil {
				return nil, false
			}
			var ok bool
			next, ok = searchContinuation(base, link.URL)
			if !ok {
				return nil, false
			}
		}
	}
	return next, true
}

func (c *Client) readSearchPage(ctx context.Context, target *url.URL, token string, remaining int64) (searchPage, int64, string) {
	var page searchPage
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), nil)
	if err != nil {
		return page, 0, "unavailable"
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/fhir+json, application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return page, 0, "unavailable"
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized {
		c.invalidateToken(ctx, token)
	}
	// Redirects cannot establish a complete and scoped result set.
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		return page, 0, "needs_review"
	}
	if resp.StatusCode != http.StatusOK {
		return page, 0, "unavailable"
	}
	limit := min(remaining, maxEncounterPageBytes)
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return page, 0, "unavailable"
	}
	size := int64(len(data))
	if size > limit || json.Unmarshal(data, &page) != nil {
		return page, 0, "needs_review"
	}
	return page, size, ""
}

func (c *Client) ReconcileEncounter(ctx context.Context, facilityID string, in EncounterInput) EncounterOutcome {
	if !c.CanReconcileEncounter(facilityID, in) {
		return EncounterOutcome{Status: "unavailable"}
	}
	return c.reconcilePublication(ctx, encounterPath, url.Values{"subject": {in.PatientIHS}}, in.identifier(), func(data json.RawMessage) EncounterOutcome {
		var r encounterResource
		if json.Unmarshal(data, &r) != nil {
			return EncounterOutcome{Status: "needs_review"}
		}
		return in.verify(r)
	})
}

func (c *Client) reconcilePublication(ctx context.Context, resourcePath string, filters url.Values, wanted identifier, verify func(json.RawMessage) EncounterOutcome) EncounterOutcome {
	ctx, cancel := context.WithTimeout(ctx, lookupTimeout)
	defer cancel()
	token, err := c.accessToken(ctx)
	if err != nil {
		return EncounterOutcome{Status: "unavailable"}
	}
	base, err := url.Parse(c.origin + resourcePath + "?" + filters.Encode())
	if err != nil {
		return EncounterOutcome{Status: "unavailable"}
	}
	target := base
	remaining := int64(maxEncounterSearchBytes)
	search := publicationSearch{total: -1, seenIDs: map[string]bool{}, match: EncounterOutcome{Status: "not_found"}}
	seenQueries := map[string]bool{}
	review := EncounterOutcome{Status: "needs_review"}
	for pageNumber := 0; pageNumber < maxEncounterPages; pageNumber++ {
		key := target.Query().Encode()
		if seenQueries[key] || remaining <= 0 {
			return review
		}
		seenQueries[key] = true
		page, size, status := c.readSearchPage(ctx, target, token, remaining)
		if status != "" {
			return EncounterOutcome{Status: status}
		}
		remaining -= size
		if !search.add(page, path.Base(resourcePath), filters, wanted, verify) {
			return review
		}
		next, ok := nextSearchPage(base, page, pageNumber == 0)
		if !ok {
			return review
		}
		if next == nil {
			if len(search.seenIDs) != search.total {
				return review
			}
			return search.match
		}
		if len(page.Entry) == 0 || len(search.seenIDs) >= search.total {
			return review
		}
		target = next
	}
	return review
}
