package web

import (
	"net/http"

	"github.com/emiliopalmerini/quintaedizione.online/internal/srd/legacy"
)

func LegacyDetailHandler(w http.ResponseWriter, r *http.Request) {
	to := legacy.Target(r.URL.Path)
	if to == "" {
		http.NotFound(w, r)
		return
	}
	if r.URL.RawQuery != "" {
		to += "?" + r.URL.RawQuery
	}
	http.Redirect(w, r, to, http.StatusMovedPermanently)
}
