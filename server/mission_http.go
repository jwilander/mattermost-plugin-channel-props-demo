package main

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/gorilla/mux"
	"github.com/mattermost/mattermost/server/public/model"
)

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func parseChannelIDsParam(q string) []string {
	if q == "" {
		return nil
	}
	parts := strings.Split(q, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		id := strings.TrimSpace(p)
		if model.IsValidId(id) {
			out = append(out, id)
		}
	}
	return out
}

func (p *Plugin) handleMissionBulkGet(w http.ResponseWriter, r *http.Request) {
	userID := r.Header.Get("Mattermost-User-ID")
	ids := parseChannelIDsParam(r.URL.Query().Get("channel_ids"))
	data, status, err := p.getMissionStatesBulk(userID, ids)
	if err != nil {
		p.API.LogError("mission bulk get failed", "error", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	if status != http.StatusOK {
		http.Error(w, http.StatusText(status), status)
		return
	}
	writeJSON(w, status, data)
}

func (p *Plugin) handleMissionSingleGet(w http.ResponseWriter, r *http.Request) {
	userID := r.Header.Get("Mattermost-User-ID")
	channelID := mux.Vars(r)["channel_id"]
	if !model.IsValidId(channelID) {
		http.Error(w, "invalid channel_id", http.StatusBadRequest)
		return
	}
	payload, status, err := p.getMissionStateForChannel(userID, channelID)
	if err != nil {
		p.API.LogError("mission get failed", "error", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	if status == http.StatusForbidden {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	writeJSON(w, http.StatusOK, payload)
}

func (p *Plugin) handleMissionPut(w http.ResponseWriter, r *http.Request) {
	userID := r.Header.Get("Mattermost-User-ID")
	channelID := mux.Vars(r)["channel_id"]
	if !model.IsValidId(channelID) {
		http.Error(w, "invalid channel_id", http.StatusBadRequest)
		return
	}
	var patch map[string]string
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&patch); err != nil {
		http.Error(w, "invalid json body", http.StatusBadRequest)
		return
	}
	status, err := p.upsertMissionStatePatch(userID, channelID, patch)
	if err != nil {
		p.API.LogError("mission put failed", "error", err)
		if status == http.StatusBadRequest {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	if status != http.StatusOK {
		http.Error(w, http.StatusText(status), status)
		return
	}
	payload, st, err := p.getMissionStateForChannel(userID, channelID)
	if err != nil || st != http.StatusOK {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, payload)
}
