//go:build e2e

package web

import (
	"encoding/json"
	"flag"
	"html"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	jsondata "github.com/emiliopalmerini/quintaedizione-data-ita/data/srd"
	"github.com/emiliopalmerini/quintaedizione.online/internal/srd/application/parsers"
	"github.com/emiliopalmerini/quintaedizione.online/internal/srd/domain/collections"
	"github.com/emiliopalmerini/quintaedizione.online/internal/srd/infrastructure/datastore"
	persistence "github.com/emiliopalmerini/quintaedizione.online/internal/srd/infrastructure/persistence"
)

var (
	dashboardURL   = flag.String("dashboard-url", "", "live dashboard base URL; test skips when empty")
	apiModuleDir   = flag.String("api-module-dir", "", "API module directory; resolved with go list when empty")
	writeRedirects = flag.Bool("write-dashboard-redirects", false, "refresh dashboard_redirects.tsv from checked Location headers")
	coverageReport = flag.String("coverage-report", "", "optional JSON output path for legacy route observations")
)

type dashboardCoverageResponse struct {
	Items []DashboardNameItem `json:"items"`
}

type routeObservation struct {
	Href        string `json:"href"`
	Title       string `json:"title"`
	Status      int    `json:"status"`
	Destination string `json:"destination"`
}

type catalogSourceRecord struct {
	Index string `json:"index"`
	Name  string `json:"name"`
	Class struct {
		Index string `json:"index"`
	} `json:"class"`
}

var pageTitle = regexp.MustCompile(`(?is)<title[^>]*>\s*(.*?)\s*</title>`)

func TestDashboardReferenceCoverage(t *testing.T) {
	routes := oldEmbeddedDetailRoutes(t)
	t.Logf("raw embedded detail URLs=%d", len(routes))
	if len(routes) != 2099 {
		t.Fatalf("raw embedded sources produce %d old detail URLs, want 2,099", len(routes))
	}
	if *dashboardURL == "" {
		t.Skip("pass -dashboard-url to check the live dashboard")
	}
	client := &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	lastRequest := time.Time{}
	get := func(path string) (*http.Response, []byte, error) {
		if wait := time.Until(lastRequest.Add(17 * time.Millisecond)); wait > 0 {
			time.Sleep(wait)
		}
		req, err := http.NewRequest(http.MethodGet, strings.TrimRight(*dashboardURL, "/")+path, nil)
		if err != nil {
			return nil, nil, err
		}
		resp, err := client.Do(req)
		lastRequest = time.Now()
		if err != nil {
			return nil, nil, err
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		return resp, body, err
	}

	names := make(map[string]map[string]DashboardNameItem)
	for _, edition := range []string{"5e", "5.5e"} {
		resp, body, err := get("/dashboard/names?edition=" + url.QueryEscape(edition))
		if err != nil {
			t.Fatalf("fetch names for %s: %v", edition, err)
		}
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("names for %s returned HTTP %d: %s", edition, resp.StatusCode, body)
		}
		var payload dashboardCoverageResponse
		if err := json.Unmarshal(body, &payload); err != nil {
			t.Fatalf("decode names for %s: %v", edition, err)
		}
		names[edition] = make(map[string]DashboardNameItem, len(payload.Items))
		for _, item := range payload.Items {
			if _, duplicate := names[edition][item.Href]; duplicate {
				t.Errorf("duplicate dashboard URL for %s: %s", edition, item.Href)
			}
			names[edition][item.Href] = item
		}
		t.Logf("edition=%s dashboard_names=%d", edition, len(payload.Items))
	}

	apiDir := *apiModuleDir
	if apiDir == "" {
		cmd := exec.CommandContext(t.Context(), "go", "list", "-m", "-f", "{{.Dir}}", "github.com/prodzombie/quintaedizione.api")
		output, err := cmd.Output()
		if err != nil {
			t.Fatalf("resolve API module directory: %v", err)
		}
		apiDir = strings.TrimSpace(string(output))
	}
	expected, expectedAliases := expectedCatalogNames(t, filepath.Join(apiDir, "data", "srd"))
	totalCatalog := 0
	for _, edition := range []string{"5e", "5.5e"} {
		for href, expectedRecord := range expected[edition] {
			totalCatalog++
			actual, ok := names[edition][href]
			if !ok {
				t.Errorf("missing catalog name: edition=%s href=%s", edition, href)
				continue
			}
			if actual.Name != expectedRecord.Name {
				t.Errorf("name mismatch at %s: want %q got %q", href, expectedRecord.Name, actual.Name)
			}
			if actual.Alias != expectedAliases[edition][href] {
				t.Errorf("English alias mismatch at %s: want %q got %q", href, expectedAliases[edition][href], actual.Alias)
			}
		}
	}
	if totalCatalog != 3049 {
		t.Errorf("independent catalog projection has %d identities, want 3,049", totalCatalog)
	}

	observed := make([]routeObservation, 0, len(routes))
	direct, redirected, missing, other, badDestination, missingDirectName, directTitleMismatch := 0, 0, 0, 0, 0, 0, 0
	for _, href := range routes {
		resp, body, err := get(href)
		if err != nil {
			t.Errorf("GET %s: %v", href, err)
			observed = append(observed, routeObservation{Href: href})
			missing++
			continue
		}
		destination := href
		if location := resp.Header.Get("Location"); location != "" {
			base, _ := url.Parse(strings.TrimRight(*dashboardURL, "/") + href)
			ref, parseErr := url.Parse(location)
			if parseErr == nil && base != nil {
				destination = base.ResolveReference(ref).RequestURI()
			} else {
				destination = location
			}
		}
		edition := editionFromLegacyHref(href)
		if edition == "" {
			edition = editionFromLegacyHref(destination)
		}
		htmlTitle := ""
		if match := pageTitle.FindSubmatch(body); len(match) > 1 {
			htmlTitle = strings.TrimSuffix(html.UnescapeString(strings.TrimSpace(string(match[1]))), " — quintaedizione.online")
		}
		title := names[edition][destination].Name
		if title == "" {
			title = htmlTitle
		}
		observed = append(observed, routeObservation{Href: href, Title: title, Status: resp.StatusCode, Destination: destination})
		switch resp.StatusCode {
		case http.StatusOK:
			direct++
			if title == "" || names[edition][href].Name == "" {
				missingDirectName++
			} else if htmlTitle != "" && title != htmlTitle {
				directTitleMismatch++
			}
		case http.StatusMovedPermanently, http.StatusFound, http.StatusPermanentRedirect, http.StatusTemporaryRedirect:
			redirected++
			if !strings.HasPrefix(destination, "/catalog/") || names[edition][destination].Name == "" {
				badDestination++
			}
		case http.StatusNotFound, http.StatusGone:
			missing++
		default:
			other++
		}
	}
	if missing == 0 && other == 0 && badDestination == 0 && direct == 380 && redirected == 1719 {
		var table strings.Builder
		for _, route := range observed {
			if route.Status == http.StatusMovedPermanently && !strings.HasPrefix(route.Href, "/srd/mostri/") {
				table.WriteString(route.Href + "\t" + route.Destination + "\n")
			}
		}
		if *writeRedirects {
			if err := os.WriteFile("dashboard_redirects.tsv", []byte(table.String()), 0o644); err != nil {
				t.Fatal(err)
			}
		} else if table.String() != dashboardRedirectData {
			t.Error("dashboard redirects differ from the live routes; verify changes before refreshing with -write-dashboard-redirects")
		}
	}
	if *coverageReport != "" {
		encoded, err := json.MarshalIndent(observed, "", "  ")
		if err != nil {
			t.Fatalf("encode route observations: %v", err)
		}
		if err := os.WriteFile(*coverageReport, append(encoded, '\n'), 0o644); err != nil {
			t.Fatalf("write route observations: %v", err)
		}
	}
	t.Logf("legacy URLs=%d direct=%d redirects=%d missing=%d other=%d bad_redirect_targets=%d direct_without_name=%d direct_title_mismatch=%d", len(routes), direct, redirected, missing, other, badDestination, missingDirectName, directTitleMismatch)

	nameTotal := 0
	for edition, editionNames := range names {
		nameTotal += len(editionNames)
		want := len(expected[edition]) + directCountForEdition(routes, observed, edition)
		if len(editionNames) != want {
			t.Errorf("dashboard names for %s=%d, want catalog+direct=%d", edition, len(editionNames), want)
		}
	}
	if nameTotal != 3429 {
		t.Errorf("dashboard names total=%d, want 3,429", nameTotal)
	}
	if direct != 380 || redirected != 1719 || missing != 0 || other != 0 || badDestination != 0 || missingDirectName != 0 || directTitleMismatch != 0 {
		t.Errorf("legacy route coverage differs: direct=%d redirects=%d missing=%d other=%d bad_redirect_targets=%d direct_without_name=%d direct_title_mismatch=%d", direct, redirected, missing, other, badDestination, missingDirectName, directTitleMismatch)
	}
}

func oldEmbeddedDetailRoutes(t *testing.T) []string {
	t.Helper()
	crossLinker, err := parsers.NewCrossLinker(jsondata.Files)
	if err != nil {
		t.Fatalf("initialize embedded crosslinker: %v", err)
	}
	loader := datastore.NewLoader(jsondata.Files, parsers.NewMarkdownRenderer(crossLinker))
	data, _, err := loader.LoadAll()
	if err != nil {
		t.Fatalf("load embedded SRD sources: %v", err)
	}
	datastore.EnrichDescriptions(data)
	store := datastore.NewStore(data)
	index := persistence.NewSearchRepository(store, "")
	seen := make(map[string]bool)
	var routes []string
	for _, collection := range collections.GetAllCollections() {
		items, err := index.GetSearchableItems(t.Context(), collection.String())
		if err != nil {
			t.Fatalf("list %s source items: %v", collection, err)
		}
		for _, item := range items {
			source, slug, ok := strings.Cut(item.ID, "/")
			if !ok || (source != "5e" && source != "5.5e") {
				continue
			}
			href := embeddedHref(collection.String(), source, slug)
			if href == "" {
				continue
			}
			if seen[href] {
				t.Errorf("duplicate embedded URL %s", href)
				continue
			}
			seen[href] = true
			routes = append(routes, href)
		}
	}
	sort.Strings(routes)
	return routes
}

func expectedCatalogNames(t *testing.T, root string) (map[string]map[string]catalogSourceRecord, map[string]map[string]string) {
	t.Helper()
	kinds := map[string]string{
		"Ability-Scores": "ability-scores", "Alignments": "alignments", "Backgrounds": "backgrounds", "Classes": "classes",
		"Conditions": "conditions", "Damage-Types": "damage-types", "Equipment": "equipment", "Equipment-Categories": "equipment-categories",
		"Feats": "feats", "Languages": "languages", "Magic-Items": "magic-items", "Monsters": "monsters", "Poisons": "poisons",
		"Proficiencies": "proficiencies", "Races": "races", "Rules": "rules", "Skills": "skills", "Species": "species",
		"Spells": "spells", "Subclasses": "subclasses",
	}
	names := map[string]map[string]catalogSourceRecord{"5e": {}, "5.5e": {}}
	aliases := map[string]map[string]string{"5e": {}, "5.5e": {}}
	for _, edition := range []string{"5e", "5.5e"} {
		italianFiles, err := filepath.Glob(filepath.Join(root, edition, "it", "*.json"))
		if err != nil {
			t.Fatalf("list %s Italian records: %v", edition, err)
		}
		for _, itFile := range italianFiles {
			collection := strings.TrimSuffix(strings.TrimPrefix(filepath.Base(itFile), "5e-SRD-"), ".json")
			kind := kinds[collection]
			if kind == "" {
				continue
			}
			itRecords := readCatalogRecords(t, itFile)
			enFile := filepath.Join(root, edition, "en", filepath.Base(itFile))
			enByKey := make(map[string]catalogSourceRecord)
			for _, record := range readCatalogRecords(t, enFile) {
				enByKey[catalogIdentity(kind, record)] = record
			}
			for _, record := range itRecords {
				if record.Index == "" || record.Name == "" {
					continue
				}
				href := catalogHref(edition, kind, record.Index, record.Class.Index)
				if href == "" {
					t.Fatalf("cannot project source identity %s/%s/%s", edition, kind, record.Index)
				}
				names[edition][href] = record
				aliases[edition][href] = enByKey[catalogIdentity(kind, record)].Name
			}
		}
	}
	return names, aliases
}

func catalogIdentity(kind string, record catalogSourceRecord) string {
	return kind + "\x00" + record.Index + "\x00" + record.Class.Index
}

func readCatalogRecords(t *testing.T, file string) []catalogSourceRecord {
	t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatalf("read independent source %s: %v", file, err)
	}
	var records []catalogSourceRecord
	if err := json.Unmarshal(data, &records); err != nil {
		t.Fatalf("decode independent source %s: %v", file, err)
	}
	return records
}

func directCountForEdition(routes []string, observed []routeObservation, edition string) int {
	count := 0
	for i, href := range routes {
		if editionFromLegacyHref(href) == edition && observed[i].Status == http.StatusOK {
			count++
		}
	}
	return count
}

func editionFromLegacyHref(href string) string {
	for _, edition := range []string{"5.5e", "5e"} {
		if strings.Contains(href, "/"+edition+"/") {
			return edition
		}
	}
	return ""
}
