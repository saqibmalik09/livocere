package api

import (
	"encoding/json"
	"net/http"

	"xani.dev/identity/internal/settings"
	"xani.dev/pkg/httpx"
)

// PK ranking operator policy. Stages still carry their own reward_currency;
// reward_currency here can override every stage grant (coins / diamonds /
// beans) or leave each stage as-is ("stage").
var pkRankControls = []sellerControl{
	{Key: settings.KeyPkRankEnabled, Name: "enabled", Kind: "bool", Def: true,
		Label: "PK ranking enabled",
		Help:  "Master switch for the Random-PK ladder. Off: no new wins are graded and no cycle grant is paid. Streak chips already on a profile stay."},
	{Key: settings.KeyPkRankCycleDays, Name: "cycle_days", Kind: "int", Def: 1, Min: 1, Max: 366,
		Label: "Ladder length (days)",
		Help:  "1 = daily. Hosts climb stages during the window; when it ends they are paid once for the highest stage they reached and the next window starts at Stage 1."},
	{Key: settings.KeyPkRankRewardCurrency, Name: "reward_currency", Kind: "enum", Def: "stage",
		Enum:  []string{"stage", "coins", "diamonds", "beans"},
		Label: "Stage rewards paid in",
		Help:  "Wallet cycle grants credit. “stage” = each stage uses its own Paid-in field. Coins / diamonds / beans = every stage grant uses that wallet. Already-paid grants do not change."},
}

func (h *handlers) writePkRankSettings(w http.ResponseWriter) {
	values := map[string]any{}
	schema := make([]map[string]any, 0, len(pkRankControls))
	for _, c := range pkRankControls {
		switch c.Kind {
		case "bool":
			values[c.Name] = h.settings.Bool(c.Key, c.Def.(bool))
		case "int":
			values[c.Name] = h.settings.Int(c.Key, c.Def.(int))
		default:
			values[c.Name] = h.settings.String(c.Key, c.Def.(string))
		}
		m := map[string]any{"name": c.Name, "kind": c.Kind, "label": c.Label, "help": c.Help}
		if c.Kind == "int" {
			m["min"], m["max"] = c.Min, c.Max
		}
		if len(c.Enum) > 0 {
			m["options"] = c.Enum
		}
		schema = append(schema, m)
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"values": values, "controls": schema})
}

// adminPkRankSettingsGet: GET /v1/admin/settings/pk-rank
func (h *handlers) adminPkRankSettingsGet(w http.ResponseWriter, _ *http.Request, _ principal) {
	h.writePkRankSettings(w)
}

// adminPkRankSettingsPut: PUT /v1/admin/settings/pk-rank
func (h *handlers) adminPkRankSettingsPut(w http.ResponseWriter, r *http.Request, _ principal) {
	var req map[string]json.RawMessage
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := h.saveControls(r.Context(), pkRankControls, req); err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.writePkRankSettings(w)
}
