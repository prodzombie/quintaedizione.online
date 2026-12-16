package web

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

type testMonsterSlugResolver map[string]string

func (r testMonsterSlugResolver) CanonicalSlug(_ context.Context, source, id string) (string, bool, error) {
	slug, ok := r[source+"/"+id]
	return slug, ok, nil
}

func TestLegacyMonsterDetailRedirectsOnlyVerifiedIdentities(t *testing.T) {
	legacy := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("legacy detail"))
	})
	mux := http.NewServeMux()
	mux.Handle("GET /srd/mostri/{source}/{slug}", LegacyMonsterDetailHandler(testMonsterSlugResolver{
		"5.5e/lupo-mannaro": "werewolf-human",
	}, legacy))

	cases := []struct {
		path         string
		wantStatus   int
		wantLocation string
		wantBody     string
	}{
		{path: "/srd/mostri/5.5e/lupo-mannaro?via=encounter", wantStatus: http.StatusMovedPermanently, wantLocation: "/catalog/monsters/5.5e/werewolf-human?via=encounter"},
		{path: "/srd/mostri/5.5e/piovra", wantStatus: http.StatusOK, wantBody: "legacy detail"},
	}
	for _, test := range cases {
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, test.path, nil))
		if response.Code != test.wantStatus || response.Header().Get("Location") != test.wantLocation || test.wantBody != "" && response.Body.String() != test.wantBody {
			t.Errorf("GET %s = status %d, Location %q, body %q", test.path, response.Code, response.Header().Get("Location"), response.Body.String())
		}
	}
}

func TestS07VerifiedMonsterAliasSharesTheCurrentCatalogHref(t *testing.T) {
	const edition, legacySlug, canonicalSlug = "5.5e", "lupo-mannaro", "werewolf-human"
	resolver := testMonsterSlugResolver{edition + "/" + legacySlug: canonicalSlug}
	mux := http.NewServeMux()
	mux.Handle("GET /srd/mostri/{source}/{slug}", LegacyMonsterDetailHandler(resolver, nil))
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/srd/mostri/"+edition+"/"+legacySlug, nil))
	aliasHref := response.Header().Get("Location")
	currentHref := catalogHref(edition, "monsters", canonicalSlug, "")
	if response.Code != http.StatusMovedPermanently || aliasHref != currentHref {
		t.Fatalf("verified alias resolved to %q, current identity is %q", aliasHref, currentHref)
	}
}
