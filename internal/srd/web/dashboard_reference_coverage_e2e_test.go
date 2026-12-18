//go:build e2e

package web

import (
	"bytes"
	"encoding/json"
	"flag"
	"io"
	"maps"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/emiliopalmerini/quintaedizione.online/internal/srd/legacy"
	"golang.org/x/net/html"
)

var (
	dashboardURL   = flag.String("dashboard-url", "", "live dashboard base URL; test skips when empty")
	apiModuleDir   = flag.String("api-module-dir", "", "API module directory; resolved with go list when empty")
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

func TestDashboardReferenceCoverage(t *testing.T) {
	routes := slices.Sorted(legacy.Paths())
	t.Logf("historical detail URLs=%d", len(routes))
	if len(routes) != 2099 {
		t.Fatalf("inventory has %d old detail URLs, want 2,099", len(routes))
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
	for edition, source := range expected {
		if len(source) == 0 || len(names[edition]) != len(source) {
			t.Errorf("%s dashboard has %d names, want all %d catalog entries", edition, len(names[edition]), len(source))
		}
	}
	t.Logf("catalog identities=%d", totalCatalog)
	t.Run("redirects", func(t *testing.T) {
		observed := make([]routeObservation, 0, len(routes))
		for _, href := range routes {
			resp, _, err := get(href)
			if err != nil {
				t.Fatalf("GET %s: %v", href, err)
			}
			destination := resp.Header.Get("Location")
			if resp.StatusCode != http.StatusMovedPermanently || destination != legacy.Target(href) {
				t.Errorf("%s returned %d %q, want 301 %q", href, resp.StatusCode, destination, legacy.Target(href))
				continue
			}
			edition := strings.Split(href, "/")[3]
			item, ok := names[edition][destination]
			if !ok || item.Name == "" {
				t.Errorf("%s redirects outside the search index to %s", href, destination)
			}
			observed = append(observed, routeObservation{Href: href, Title: item.Name, Status: resp.StatusCode, Destination: destination})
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
		t.Logf("verified redirects=%d", len(observed))
	})

	for _, edition := range []string{"5e", "5.5e"} {
		byResource := map[string][]string{}
		for _, href := range slices.Sorted(maps.Keys(names[edition])) {
			resource := strings.Split(href, "/")[2]
			byResource[resource] = append(byResource[resource], href)
		}
		for _, resource := range slices.Sorted(maps.Keys(byResource)) {
			t.Run(edition+"/"+resource, func(t *testing.T) {
				verified := 0
				for _, href := range byResource[resource] {
					pageResp, page, err := get(href)
					if err != nil {
						t.Fatalf("GET %s: %v", href, err)
					}
					entryResp, article, err := get("/dashboard/entry?ref=" + url.QueryEscape(href))
					if err != nil {
						t.Fatalf("GET entry %s: %v", href, err)
					}
					if pageResp.StatusCode != 200 || entryResp.StatusCode != 200 {
						t.Errorf("%s returned page %d, entry %d", href, pageResp.StatusCode, entryResp.StatusCode)
						continue
					}
					if !bytes.Contains(page, []byte(`id="desk-reader"`)) || !bytes.Contains(article, []byte(`data-copy-catalog="json"`)) ||
						!bytes.Contains(page, article) {
						t.Errorf("%s: direct page and reader must show the same complete article", href)
						continue
					}
					checkArticleLinks(t, href, article, names[edition])
					verified++
				}
				t.Logf("edition=%s complete articles=%d", edition, verified)
			})
		}
	}
}

func checkArticleLinks(t *testing.T, source string, article []byte, names map[string]DashboardNameItem) {
	t.Helper()
	tokens := html.NewTokenizer(bytes.NewReader(article))
	for {
		switch tokens.Next() {
		case html.ErrorToken:
			if tokens.Err() != io.EOF {
				t.Errorf("parse %s: %v", source, tokens.Err())
			}
			return
		case html.StartTagToken:
			tag, attrs := tokens.TagName()
			if string(tag) != "a" {
				continue
			}
			for attrs {
				key, value, more := tokens.TagAttr()
				attrs = more
				if string(key) != "href" {
					continue
				}
				dest, anchor, _ := strings.Cut(string(value), "#")
				switch {
				case dest == "":
					if !bytes.Contains(article, []byte(`id="`+anchor+`"`)) {
						t.Errorf("%s links to unknown anchor %s", source, anchor)
					}
				case strings.HasPrefix(dest, "/"):
					if _, ok := names[dest]; !ok {
						t.Errorf("%s links outside its catalog to %s", source, dest)
					}
				}
			}
		}
	}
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
