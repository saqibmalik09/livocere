package api

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
)

func (h *handlers) countryRatesList(w http.ResponseWriter, r *http.Request, _ principal) {
	list, err := h.store.ListCountryCoinRates(r.Context())
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteList(w, "OK", rateViews(list), "")
}

func (h *handlers) countryRatePut(w http.ResponseWriter, r *http.Request, _ principal) {
	var req struct {
		CountryID int16  `json:"country_id"`
		Dollars   string `json:"dollars"`
		Amount    int64  `json:"amount"`
		Coins     int64  `json:"coins"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if req.CountryID < 1 {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_country", "Pick a country."))
		return
	}
	if _, ok := h.svc.RefData().CountryByID(req.CountryID); !ok {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_country", "That country is not in the list."))
		return
	}
	cents, err := parseUSDCents(req.Dollars)
	if err != nil {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_dollars", "Enter dollars as 1 or 1.50."))
		return
	}
	amount := req.Amount
	if amount < 1 {
		amount = req.Coins
	}
	if amount < 1 {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_amount", "Amount must be at least 1."))
		return
	}
	out, err := h.store.UpsertCountryCoinRate(r.Context(), req.CountryID, cents, amount)
	if err != nil {
		if errors.Is(err, store.ErrBadCoinRate) {
			httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_rate", "That dollar or amount is out of range."))
			return
		}
		if errors.Is(err, store.ErrNotFound) {
			httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_country", "That country is not in the list."))
			return
		}
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Saved.", rateView(out))
}

func (h *handlers) countryRateDelete(w http.ResponseWriter, r *http.Request, _ principal) {
	id, err := pathCountryID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := h.store.DeleteCountryCoinRate(r.Context(), id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			httpx.WriteError(w, httpx.E(http.StatusNotFound, "not_found", "No rate for that country."))
			return
		}
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Removed.", map[string]any{})
}

func pathCountryID(r *http.Request) (int16, error) {
	raw := r.PathValue("id")
	n, err := strconv.ParseInt(raw, 10, 16)
	if err != nil || n < 1 {
		return 0, httpx.E(http.StatusBadRequest, "invalid_id", "Invalid country.")
	}
	return int16(n), nil
}

func parseUSDCents(raw string) (int64, error) {
	s := strings.TrimSpace(raw)
	if s == "" || strings.ContainsAny(s, "+-") {
		return 0, errBadDollars
	}
	parts := strings.SplitN(s, ".", 2)
	whole, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || whole < 0 {
		return 0, errBadDollars
	}
	frac := int64(0)
	if len(parts) == 2 {
		f := parts[1]
		if f == "" {
			f = "00"
		}
		if len(f) > 2 {
			return 0, errBadDollars
		}
		for len(f) < 2 {
			f += "0"
		}
		frac, err = strconv.ParseInt(f, 10, 64)
		if err != nil || frac < 0 {
			return 0, errBadDollars
		}
	}
	cents := whole*100 + frac
	if cents < 1 || cents > 1_000_000_000 {
		return 0, errBadDollars
	}
	return cents, nil
}

var errBadDollars = errors.New("bad dollars")

func formatDollars(cents int64) string {
	return fmt.Sprintf("%d.%02d", cents/100, cents%100)
}

func rateView(r store.CountryCoinRate) map[string]any {
	return map[string]any{
		"country_id": r.CountryID,
		"iso2":       r.ISO2,
		"name":       r.Name,
		"usd_cents":  r.USDCents,
		"dollars":    formatDollars(r.USDCents),
		"amount":     r.Coins,
		"updated_at": r.UpdatedAt,
	}
}

func rateViews(list []store.CountryCoinRate) []map[string]any {
	out := make([]map[string]any, 0, len(list))
	for _, r := range list {
		out = append(out, rateView(r))
	}
	return out
}
