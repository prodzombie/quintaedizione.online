package web

import (
	"net/http"
	"net/url"

	"github.com/emiliopalmerini/quintaedizione.online/internal/srd/legacy"
)

// RegisterLegacyRedirects keeps bookmarks working without mounting the SRD viewer.
func RegisterLegacyRedirects(mux *http.ServeMux, defaultEdition string) {
	for _, path := range []string{"/srd", "/srd/{$}", "/srd/area/{area}", "/search", "/search/dropdown", "/srd/search", "/srd/search/dropdown"} {
		mux.HandleFunc("GET "+path, redirectToSearch)
	}
	for _, group := range []string{"backgrounds", "classi", "equipaggiamenti", "glossario", "incantesimi", "mostri", "oggetti_magici", "regole", "servizi", "specie", "talenti"} {
		mux.HandleFunc("GET /srd/"+group, redirectToSearch)
		mux.HandleFunc("GET /srd/rows/"+group, redirectToSearch)
	}
	mux.Handle("GET /srd/sitemap.xml", http.RedirectHandler("/sitemap.xml", http.StatusMovedPermanently))
	mux.Handle("GET /srd/robots.txt", http.RedirectHandler("/robots.txt", http.StatusMovedPermanently))
	mux.HandleFunc("GET /srd/{collection}/{slug}", func(w http.ResponseWriter, r *http.Request) {
		redirectDetail(w, r, "/srd/"+r.PathValue("collection")+"/"+defaultEdition+"/"+r.PathValue("slug"))
	})
	mux.HandleFunc("GET /srd/{collection}/{source}/{slug}", func(w http.ResponseWriter, r *http.Request) {
		redirectDetail(w, r, r.URL.Path)
	})
}

func redirectToSearch(w http.ResponseWriter, r *http.Request) {
	in, out := r.URL.Query(), url.Values{}
	if q := in.Get("q"); q != "" {
		out.Set("q", q)
	}
	edition := in.Get("edition")
	if edition == "" {
		edition = in.Get("_source_short")
	}
	if edition == "5e" || edition == "5.5e" {
		out.Set("edition", edition)
	}
	target := url.URL{Path: "/", RawQuery: out.Encode()}
	http.Redirect(w, r, target.String(), http.StatusMovedPermanently)
}

func redirectDetail(w http.ResponseWriter, r *http.Request, path string) {
	to := legacy.Target(path)
	if to == "" {
		http.NotFound(w, r)
		return
	}
	if r.URL.RawQuery != "" {
		to += "?" + r.URL.RawQuery
	}
	http.Redirect(w, r, to, http.StatusMovedPermanently)
}
