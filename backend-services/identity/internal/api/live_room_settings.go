package api

import (
	"encoding/json"
	"net/http"
	"strings"

	"xani.dev/identity/internal/broadcast"
	"xani.dev/pkg/httpx"
)

var liveRoomControls = []sellerControl{
	{Key: broadcast.KeyKeepOpenRoleIDs, Name: "keep_open_role_ids", Kind: "string", Def: "",
		Label: "Leave without closing",
		Help:  "Roles that created a live can turn on “don’t close my room” and leave: the room stays open, the host stays on their seat, other sitters stay, and broadcast time is not ended. Empty = nobody."},
	{Key: broadcast.KeyKeepOpenLimits, Name: "keep_open_limits", Kind: "string", Def: "{}",
		Label: "Leave-seat time limits",
		Help:  "Per-role seconds after a keep-open leave before the room is closed. 0 or omitted = no limit (the default)."},
}

func (h *handlers) writeLiveRoomSettings(w http.ResponseWriter) {
	values := map[string]any{}
	schema := make([]map[string]any, 0, len(liveRoomControls))
	for _, c := range liveRoomControls {
		values[c.Name] = h.settings.String(c.Key, c.Def.(string))
		schema = append(schema, map[string]any{"name": c.Name, "kind": c.Kind, "label": c.Label, "help": c.Help})
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"values": values, "controls": schema})
}

// adminLiveRoomSettingsGet: GET /v1/admin/settings/live-rooms
func (h *handlers) adminLiveRoomSettingsGet(w http.ResponseWriter, _ *http.Request, _ principal) {
	h.writeLiveRoomSettings(w)
}

// adminLiveRoomSettingsPut: PUT /v1/admin/settings/live-rooms
func (h *handlers) adminLiveRoomSettingsPut(w http.ResponseWriter, r *http.Request, _ principal) {
	var req map[string]json.RawMessage
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if raw, ok := req["keep_open_limits"]; ok {
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_keep_open_limits", "Leave-seat limits must be a JSON object string."))
			return
		}
		s = strings.TrimSpace(s)
		if s != "" && s != "{}" {
			var obj map[string]int64
			if err := json.Unmarshal([]byte(s), &obj); err != nil {
				httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_keep_open_limits", "Leave-seat limits must be {roleId: seconds}."))
				return
			}
		}
	}
	if err := h.saveControls(r.Context(), liveRoomControls, req); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.live != nil {
		h.live.BroadcastKeepOpenPolicy()
	}
	h.writeLiveRoomSettings(w)
}
