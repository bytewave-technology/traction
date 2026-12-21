package ingest

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"

	"github.com/traction-analytics/traction/internal/store"
)

func (h *Handler) ClearKeyCache() {
	h.keyCacheMu.Lock()
	h.keyCache = map[string]*store.APIKeyContext{}
	h.keyCacheMu.Unlock()
}

func (h *Handler) InvalidateProjectSettings(projectID string) {
	h.settingsMu.Lock()
	delete(h.settingsMap, projectID)
	h.settingsMu.Unlock()
}

func (h *Handler) InvalidateCohorts(projectID string) {
	prefix := projectID + "\x00"
	h.cohortCacheMu.Lock()
	for k := range h.cohortCache {
		if strings.HasPrefix(k, prefix) {
			delete(h.cohortCache, k)
		}
	}
	h.cohortCacheMu.Unlock()
}

func (h *Handler) resolveKey(r *http.Request, bodyKey string) (*store.APIKeyContext, error) {
	key := extractPublicKey(r, bodyKey)
	if key == "" {
		return nil, store.ErrNotFound
	}
	{
		h.keyCacheMu.RLock()
		cached, ok := h.keyCache[key]
		h.keyCacheMu.RUnlock()
		if ok {
			return cached, nil
		}
		akc, err := h.flagStore.ResolveAPIKey(r.Context(), key)
		if err != nil {
			return nil, err
		}
		if akc.Project.IsDemo { // sample data stays as it was seeded
			return nil, store.ErrForbidden
		}
		h.keyCacheMu.Lock()
		h.keyCache[key] = akc
		h.keyCacheMu.Unlock()
		return akc, nil
	}
}

func (h *Handler) getSettings(r *http.Request, projectID string) *store.ProjectSettings {
	if h.identity == nil {
		return nil
	}
	h.settingsMu.RLock()
	ps, ok := h.settingsMap[projectID]
	h.settingsMu.RUnlock()
	if ok {
		return ps
	}
	ps, err := h.identity.GetProjectSettings(r.Context(), projectID)
	if err != nil {
		return nil
	}
	h.settingsMu.Lock()
	h.settingsMap[projectID] = ps
	h.settingsMu.Unlock()
	return ps
}

func isIgnoredIP(ipStr, ignoredList string) bool {
	if strings.TrimSpace(ignoredList) == "" || strings.TrimSpace(ipStr) == "" {
		return false
	}
	parsedIP := net.ParseIP(strings.TrimSpace(ipStr))
	for _, entry := range strings.Split(ignoredList, ",") {
		e := strings.TrimSpace(entry)
		if e == "" {
			continue
		}
		if e == ipStr {
			return true
		}
		if parsedIP != nil && strings.Contains(e, "/") {
			if _, cidr, err := net.ParseCIDR(e); err == nil && cidr.Contains(parsedIP) {
				return true
			}
		}
	}
	return false
}

func isLikelyBot(ua string) bool {
	l := strings.ToLower(ua)
	for _, sig := range []string{"bot/", "spider", "crawl", "slurp", "lighthouse", "headlesschrome", "pingdom", "uptimerobot"} {
		if strings.Contains(l, sig) {
			return true
		}
	}
	return false
}

// syncIdentityEvents merges persons ($identify, $create_alias), keeps their
// properties ($set, $set_once) and group traits ($groupidentify). An event
// with $process_person_profile: false leaves persons alone.
func (h *Handler) syncIdentityEvents(r *http.Request, projectID, cookielessID string, events []store.Event) {
	if h.identity == nil {
		return
	}
	ctx := r.Context()
	ps := h.getSettings(r, projectID)
	isCookieless := ps == nil || ps.PersistenceMode != "localStorage"
	for _, ev := range events {
		var props map[string]any
		_ = json.Unmarshal([]byte(ev.PropertiesJSON), &props)

		switch ev.EventName {
		case "$identify":
			if anonID, ok := props["$anon_distinct_id"].(string); ok && strings.TrimSpace(anonID) != "" {
				_, _ = h.identity.AliasDistinctID(ctx, projectID, anonID, ev.DistinctID)
			} else if isCookieless && cookielessID != "" && cookielessID != ev.DistinctID {
				// Safely stitch pre-login cookieless traffic only when that hash
				// isn't already tied to another identified person (avoids merging NAT peers).
				cp, err := h.identity.GetPersonByDistinctID(ctx, projectID, cookielessID)
				if errors.Is(err, store.ErrNotFound) || (err == nil && len(cp.DistinctIDs) == 1 && cp.DistinctIDs[0] == cookielessID) {
					_, _ = h.identity.AliasDistinctID(ctx, projectID, cookielessID, ev.DistinctID)
				}
			}
		case "$create_alias":
			if alias, ok := props["alias"].(string); ok && strings.TrimSpace(alias) != "" {
				_, _ = h.identity.AliasDistinctID(ctx, projectID, ev.DistinctID, alias)
			}
		case "$groupidentify":
			gType := strings.ToLower(strings.TrimSpace(fmt.Sprint(props["$group_type"])))
			gKey := strings.TrimSpace(fmt.Sprint(props["$group_key"]))
			gSet, _ := props["$group_set"].(map[string]any)
			if gType != "" && gKey != "" && gType != "<nil>" && gKey != "<nil>" {
				_ = h.identity.UpsertGroup(ctx, &store.Group{
					ProjectID:  projectID,
					GroupType:  gType,
					GroupKey:   gKey,
					Properties: gSet,
					UpdatedAt:  ev.Timestamp,
				})
			}
			continue
		}

		if props["$process_person_profile"] == false {
			continue
		}
		set, _ := props["$set"].(map[string]any)
		setOnce, _ := props["$set_once"].(map[string]any)
		if ev.EventName == "$identify" && set == nil && setOnce == nil {
			// Traction's identify(id, traits) sends the traits as properties.
			set = map[string]any{}
			for k, v := range props {
				if !strings.HasPrefix(k, "$") {
					set[k] = v
				}
			}
		}
		if len(set) == 0 && len(setOnce) == 0 && ev.EventName != "$identify" {
			continue
		}
		merged := map[string]any{}
		if len(setOnce) > 0 {
			var existing map[string]any
			if p, err := h.identity.GetPersonByDistinctID(ctx, projectID, ev.DistinctID); err == nil {
				existing = p.Properties
			}
			for k, v := range setOnce {
				if _, ok := existing[k]; !ok {
					merged[k] = v
				}
			}
		}
		for k, v := range set {
			merged[k] = v
		}
		_, _ = h.identity.UpsertPerson(ctx, projectID, ev.DistinctID, merged, ev.Timestamp)
	}
}

// eventGroups places the event's groups ($groups: {"workspace": "ws_1"}) in
// the events columns of their types. A $groupidentify event belongs to the
// group it describes.
func (h *Handler) eventGroups(r *http.Request, projectID, eventName string, props map[string]any) [store.MaxGroupTypes]string {
	var out [store.MaxGroupTypes]string
	if h.identity == nil || props == nil {
		return out
	}
	set := func(groupType string, key any) {
		gt := strings.ToLower(strings.TrimSpace(groupType))
		gk := strings.TrimSpace(fmt.Sprint(key))
		if gt == "" || gk == "" || key == nil {
			return
		}
		idx, ok := h.groupIndex(r, projectID, gt)
		if ok {
			out[idx] = truncate(gk, 256)
		}
	}
	if groups, ok := props["$groups"].(map[string]any); ok {
		for gt, key := range groups {
			set(gt, key)
		}
	}
	if eventName == "$groupidentify" {
		if gt, ok := props["$group_type"].(string); ok {
			set(gt, props["$group_key"])
		}
	}
	return out
}

func (h *Handler) groupIndex(r *http.Request, projectID, groupType string) (int, bool) {
	key := projectID + "\x00" + groupType
	if v, ok := h.groupIdx.Load(key); ok {
		return v.(int), true
	}
	idx, err := h.identity.GroupTypeIndex(r.Context(), projectID, groupType)
	if err != nil {
		// More group types than columns: the event keeps the others.
		return 0, false
	}
	h.groupIdx.Store(key, idx)
	return idx, true
}
