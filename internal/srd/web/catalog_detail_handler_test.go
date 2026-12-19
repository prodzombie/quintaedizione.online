package web

import (
	"context"
	"encoding/json"
	"html"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/emiliopalmerini/quintaedizione.online/internal/srd/infrastructure/persistence/catalog"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type catalogDetailStub struct {
	detail catalog.Detail
	err    error
}

func (s catalogDetailStub) GetDetail(context.Context, string, string, string) (catalog.Detail, error) {
	return s.detail, s.err
}

func TestCatalogAndReaderDistinguishMissingEntriesFromOutages(t *testing.T) {
	snapshots := catalog.NewSearchSnapshots(map[string]catalog.SearchDocumentReader{
		"5.5e": namesSnapshotReader{items: []catalog.SearchDocument{{
			ResourceType: "rules", Slug: "combat", Name: "Combattimento",
		}}},
	})
	for code, want := range map[codes.Code]int{
		codes.NotFound: http.StatusNotFound, codes.Unavailable: http.StatusServiceUnavailable,
	} {
		readers := map[string]CatalogDetailReader{"5.5e": catalogDetailStub{err: status.Error(code, "backend")}}
		mux := http.NewServeMux()
		mux.Handle("GET /catalog/{resource}/{edition}/{slug}", CatalogDetailByEditionHandler(readers, "5.5e"))
		RegisterDashboardRoutes(mux, snapshots, "5.5e", readers)
		for _, path := range []string{"/catalog/rules/5.5e/combat", "/dashboard/entry?ref=/catalog/rules/5.5e/combat"} {
			response := httptest.NewRecorder()
			mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
			if response.Code != want {
				t.Errorf("GET %s with gRPC %s returned %d, want %d", path, code, response.Code, want)
			}
		}
	}
}

func assertReadingOrder(t *testing.T, body string, parts []string) {
	t.Helper()
	last := -1
	for _, part := range parts {
		index := strings.Index(body, part)
		if index <= last {
			t.Fatalf("missing or out of order: %q in %s", part, body)
		}
		last = index
	}
}

func TestR06PartialSpellShowsAvailableFieldsWithoutFullExports(t *testing.T) {
	stub := catalogDetailStub{detail: catalog.Detail{
		ResourceType: "spells", Slug: "fireball", Name: "Palla di fuoco", Complete: false,
		Fields: map[string]any{"range": "45 m"},
	}}
	mux := http.NewServeMux()
	mux.Handle("GET /catalog/{resource}/{edition}/{slug}", CatalogDetailByEditionHandler(map[string]CatalogDetailReader{"5e": stub, "5.5e": stub}, "5.5e"))
	for _, edition := range []string{"5e", "5.5e"} {
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/catalog/spells/"+edition+"/fireball", nil))
		body := response.Body.String()
		if response.Code != http.StatusOK {
			t.Fatalf("%s detail returned %d: %s", edition, response.Code, body)
		}
		for _, expected := range []string{"Palla di fuoco", "Gittata", "45 m", "dettaglio completo non è disponibile"} {
			if !strings.Contains(body, expected) {
				t.Errorf("%s detail is missing %q", edition, expected)
			}
		}
		if strings.Contains(body, "data-copy-catalog=") || strings.Contains(body, "Copia Markdown") || strings.Contains(body, "Copia JSON") {
			t.Errorf("%s partial detail advertised full-entry exports", edition)
		}
	}
}

func TestR01ReaderAnswerPrecedesExportControls(t *testing.T) {
	stub := catalogDetailStub{detail: catalog.Detail{
		ResourceType: "spells", Slug: "fireball", Name: "Palla di fuoco", Complete: true,
		Fields: map[string]any{"description": "Il fuoco si diffonde nell'area."},
	}}
	for edition, year := range map[string]string{"5e": "2014", "5.5e": "2024"} {
		mux := http.NewServeMux()
		mux.Handle("GET /catalog/{resource}/{edition}/{slug}", CatalogDetailByEditionHandler(map[string]CatalogDetailReader{edition: stub}, edition))
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/catalog/spells/"+edition+"/fireball", nil))
		body := html.UnescapeString(response.Body.String())
		ordered := []string{`data-catalog-edition="` + edition + `"`, `<p class="catalog-edition">Incantesimo · ` + year + `</p>`, `<h1 id="item-title" class="item-title">Palla di fuoco</h1>`, "Il fuoco si diffonde nell'area.", `data-copy-catalog="markdown"`}
		assertReadingOrder(t, body, ordered)
	}
}

func TestR02SuppliedMarkdownRendersAsSafeReadableProse(t *testing.T) {
	stub := catalogDetailStub{detail: catalog.Detail{
		ResourceType: "rules", Slug: "fixture", Name: "Regola", Complete: true,
		Fields: map[string]any{"description": "Primo paragrafo.\n\nSecondo **importante**.\n\n- Uno\n- Due\n\n<script>alert(1)</script>\n\n[pericolo](javascript:alert(1))"},
	}}
	mux := http.NewServeMux()
	mux.Handle("GET /catalog/{resource}/{edition}/{slug}", CatalogDetailByEditionHandler(map[string]CatalogDetailReader{"5e": stub}, "5e"))
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/catalog/rules/5e/fixture", nil))
	visible, _, _ := strings.Cut(response.Body.String(), "<pre id=")
	_, visible, _ = strings.Cut(visible, `<article `)
	visible, _, _ = strings.Cut(visible, "</article>")
	for _, expected := range []string{"<p>Primo paragrafo.</p>", "<strong>importante</strong>", "<li>Uno</li>", "<li>Due</li>"} {
		if !strings.Contains(visible, expected) {
			t.Errorf("rendered prose missing %q in %s", expected, visible)
		}
	}
	if strings.Contains(visible, "<script>") || strings.Contains(visible, "alert(1)") || strings.Contains(visible, "**importante**") || strings.Contains(visible, `href="javascript:`) {
		t.Fatalf("unsafe or unrendered Markdown reached the page: %s", visible)
	}
}

func TestR03ComparisonTableRendersColumnAndRowHeaders(t *testing.T) {
	got := renderCatalogProse("| Livello | Beneficio |\n| :--- | ---: |\n| 1 | Ira |\n| 2 | Ira migliorata |")
	for _, expected := range []string{`tabindex="0" role="region" aria-label="Tabella"><table>`, `</table></div>`, `<th scope="col" align="left">Livello</th>`, `<th scope="col" align="right">Beneficio</th>`, `<th scope="row" align="left">1</th>`, `<td align="right">Ira</td>`, `<th scope="row" align="left">2</th>`, `<td align="right">Ira migliorata</td>`} {
		if !strings.Contains(got, expected) {
			t.Errorf("table output missing %q in %s", expected, got)
		}
	}
}

func TestR04ChoiceShowsRequiredCountAndAlternatives(t *testing.T) {
	stub := catalogDetailStub{detail: catalog.Detail{ResourceType: "feats", Slug: "fixture", Name: "Talento", Complete: true,
		Fields: map[string]any{"choice": map[string]any{"choose": 2, "from": map[string]any{"options": []any{
			map[string]any{"name": "Opzione A", "description": "Beneficio A"},
			map[string]any{"name": "Opzione B", "description": "Beneficio B"},
			map[string]any{"name": "Opzione C", "description": "Beneficio C"},
			map[string]any{"name": "Opzione D", "description": "Beneficio D"},
		}}}}}}
	mux := http.NewServeMux()
	mux.Handle("GET /catalog/{resource}/{edition}/{slug}", CatalogDetailByEditionHandler(map[string]CatalogDetailReader{"5e": stub}, "5e"))
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/catalog/feats/5e/fixture", nil))
	body := html.UnescapeString(response.Body.String())
	if !strings.Contains(body, "Scegli 2") {
		t.Fatalf("choice count not rendered: %s", body)
	}
	last := -1
	for _, option := range []string{"Opzione A", "Opzione B", "Opzione C", "Opzione D"} {
		index := strings.Index(body, "<span>"+option+"</span>")
		if index <= last {
			t.Fatalf("choice alternatives missing or reordered: %s", body)
		}
		last = index
	}
}

func TestR05FalseAndZeroRenderWithoutAbsentSections(t *testing.T) {
	stub := catalogDetailStub{detail: catalog.Detail{ResourceType: "spells", Slug: "fixture", Name: "Incantesimo", Complete: true,
		Fields: map[string]any{"level": 0, "casting": map[string]any{"ritual": false}, "duration": nil}}}
	mux := http.NewServeMux()
	mux.Handle("GET /catalog/{resource}/{edition}/{slug}", CatalogDetailByEditionHandler(map[string]CatalogDetailReader{"5e": stub}, "5e"))
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/catalog/spells/5e/fixture", nil))
	body := response.Body.String()
	for _, expected := range []string{"<dt>Livello</dt>", "<dd><span>0</span></dd>", "<dt>Rituale</dt>", "<dd><span>No</span></dd>"} {
		if !strings.Contains(body, expected) {
			t.Errorf("meaningful value missing %q in %s", expected, body)
		}
	}
	if strings.Contains(body, "<dt>Durata</dt>") {
		t.Fatal("nil optional duration rendered as an empty section")
	}
}

func TestR07FireballResolutionPrecedesCastingInstructions(t *testing.T) {
	stub := catalogDetailStub{detail: catalog.Detail{ResourceType: "spells", Slug: "fireball", Name: "Palla di fuoco", Complete: true,
		Fields: map[string]any{
			"level":       3,
			"targeting":   map[string]any{"range": "45 metri"},
			"description": "Il fuoco si diffonde nell'area.",
			"effects": map[string]any{
				"savingThrow": map[string]any{"dcType": map[string]any{"name": "DES", "slug": "dex"}, "dcSuccess": "half"},
				"damage":      []any{map[string]any{"damageType": map[string]any{"name": "Fuoco"}, "damageAtSlotLevel": map[string]any{"3": "8d6"}}},
			},
			"casting": map[string]any{"time": "azione"},
		}}}
	mux := http.NewServeMux()
	mux.Handle("GET /catalog/{resource}/{edition}/{slug}", CatalogDetailByEditionHandler(map[string]CatalogDetailReader{"5.5e": stub}, "5.5e"))
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/catalog/spells/5.5e/fireball", nil))
	body := response.Body.String()
	article, _, _ := strings.Cut(body, "<pre id=")
	ordered := []string{`<h2 id="spell-resolution-title">Risoluzione</h2>`, "Tiro salvezza su Destrezza", "Fallito", "8d6 Fuoco", "Riuscito", "Metà dei danni", "Tempo di lancio", "Il fuoco si diffonde nell'area."}
	assertReadingOrder(t, article, ordered)
}

func TestR08VerifiedAreaIsSeparateFromRangeAndUnverifiedSizeStaysHidden(t *testing.T) {
	for _, tc := range []struct {
		name         string
		area         map[string]any
		wantArea     string
		wantOriginal string
	}{
		{
			name:     "verified radius",
			area:     map[string]any{"type": "radius", "size": 20, "measurement": map[string]any{"kind": "radius", "value": 6, "unit": "m"}},
			wantArea: "Raggio 6 m",
		},
		{
			name:         "unverified size",
			area:         map[string]any{"type": "radius", "size": 20},
			wantOriginal: "L'area segue la formulazione originale.",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stub := catalogDetailStub{detail: catalog.Detail{ResourceType: "spells", Slug: "area-test", Name: "Prova dell'area", Complete: true,
				Fields: map[string]any{
					"targeting":   map[string]any{"range": "45 metri", "areaOfEffect": tc.area},
					"description": []any{tc.wantOriginal},
				}}}
			mux := http.NewServeMux()
			mux.Handle("GET /catalog/{resource}/{edition}/{slug}", CatalogDetailByEditionHandler(map[string]CatalogDetailReader{"5.5e": stub}, "5.5e"))
			response := httptest.NewRecorder()
			mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/catalog/spells/5.5e/area-test", nil))
			responseBody := response.Body.String()
			article, _, _ := strings.Cut(responseBody, "<pre id=")
			if !strings.Contains(responseBody, `&#34;size&#34;: 20`) {
				t.Errorf("original area size missing from the JSON export: %s", responseBody)
			}
			if !strings.Contains(article, "45 metri") {
				t.Errorf("spell range missing: %s", article)
			}
			if tc.wantArea != "" {
				if !strings.Contains(article, tc.wantArea) {
					t.Errorf("verified spell area %q missing: %s", tc.wantArea, article)
				}
			} else {
				if !strings.Contains(article, tc.wantOriginal) {
					t.Errorf("original wording missing when area measurement is absent: %s", article)
				}
				if strings.Contains(article, "Area di effetto") || strings.Contains(article, ">20<") {
					t.Errorf("unverified area size was exposed: %s", article)
				}
			}
		})
	}
}

func TestR09SlotScalingFollowsSpellResolution(t *testing.T) {
	stub := catalogDetailStub{detail: catalog.Detail{ResourceType: "spells", Slug: "spell-fixture", Name: "Incantesimo di prova", Complete: true,
		Fields: map[string]any{
			"level":       3,
			"targeting":   map[string]any{"range": "45 metri", "areaOfEffect": map[string]any{"type": "radius", "size": 20, "measurement": map[string]any{"kind": "radius", "value": 6, "unit": "m"}}},
			"description": "Testo completo di prova.",
			"effects": map[string]any{
				"savingThrow": map[string]any{"dcType": map[string]any{"name": "DES", "slug": "dex"}, "dcSuccess": "half", "description": "Dettaglio aggiuntivo fornito dalla fonte."},
				"damage": []any{
					map[string]any{"damageType": map[string]any{"name": "Tipo A"}, "damageAtSlotLevel": map[string]any{"3": "8d6", "4": "9d6"}},
					map[string]any{"damageType": map[string]any{"name": "Tipo B"}, "damageAtSlotLevel": map[string]any{"3": "1d6", "4": "2d6"}},
				},
			},
			"casting": map[string]any{"time": "azione"},
		}}}
	mux := http.NewServeMux()
	mux.Handle("GET /catalog/{resource}/{edition}/{slug}", CatalogDetailByEditionHandler(map[string]CatalogDetailReader{"5.5e": stub}, "5.5e"))
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/catalog/spells/5.5e/spell-fixture", nil))
	article, _, _ := strings.Cut(response.Body.String(), "<pre id=")
	ordered := []string{"Risoluzione", "8d6 Tipo A", "1d6 Tipo B", "Metà dei danni", "Dettaglio aggiuntivo fornito dalla fonte.", "Area di effetto", "Raggio 6 m", "Tempo di lancio", "Testo completo di prova.", "Progressione per livello", "9d6 Tipo A", "2d6 Tipo B"}
	assertReadingOrder(t, article, ordered)
	if strings.Count(article, "Dettaglio aggiuntivo fornito dalla fonte.") != 1 {
		t.Fatal("source outcome detail should appear once")
	}
}

func TestR10MonsterCombatSummaryPrecedesLongEntries(t *testing.T) {
	stub := catalogDetailStub{detail: catalog.Detail{ResourceType: "monsters", Slug: "goblin-guerriero", Name: "Goblin guerriero", Complete: true,
		Fields: map[string]any{
			"armorClass": []any{
				map[string]any{"value": 15, "armor": []any{
					map[string]any{"slug": "leather-armor", "name": "Armatura di cuoio"},
					map[string]any{"slug": "shield", "name": "Scudo"},
				}},
			},
			"hitPoints": map[string]any{"value": 10, "dice": "3d6"},
			"speed":     map[string]any{"walk": "9 m"}, "challengeRating": 0.25,
			"actions": []any{map[string]any{"name": "Scimitarra", "description": "Attacca con la scimitarra."}},
		}}}
	mux := http.NewServeMux()
	mux.Handle("GET /catalog/{resource}/{edition}/{slug}", CatalogDetailByEditionHandler(map[string]CatalogDetailReader{"5.5e": stub}, "5.5e"))
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/catalog/monsters/5.5e/goblin-guerriero", nil))
	body := response.Body.String()
	article, _, _ := strings.Cut(body, "<pre id=")
	ordered := []string{"Statistiche di combattimento", "CA", ">15<", "PF", ">10<", "Velocità", "9 m", "GS", "1/4", `href="/catalog/equipment/5.5e/leather-armor"`, "Armatura di cuoio", `href="/catalog/equipment/5.5e/shield"`, "Scudo", "3d6", "Scimitarra"}
	assertReadingOrder(t, article, ordered)
	noHover := catalogDetailStub{detail: catalog.Detail{ResourceType: "monsters", Slug: "no-hover", Name: "Mostro", Complete: true, Fields: map[string]any{"speed": map[string]any{"walk": "9 m", "hover": false}}}}
	noHoverMux := http.NewServeMux()
	noHoverMux.Handle("GET /catalog/{resource}/{edition}/{slug}", CatalogDetailByEditionHandler(map[string]CatalogDetailReader{"5.5e": noHover}, "5.5e"))
	noHoverResponse := httptest.NewRecorder()
	noHoverMux.ServeHTTP(noHoverResponse, httptest.NewRequest(http.MethodGet, "/catalog/monsters/5.5e/no-hover", nil))
	if !strings.Contains(noHoverResponse.Body.String(), "Non fluttua") {
		t.Fatalf("explicit false hover fact was lost: %s", noHoverResponse.Body.String())
	}
}

func TestR11MonsterActionTimingAndSkillsStayDistinct(t *testing.T) {
	stub := catalogDetailStub{detail: catalog.Detail{ResourceType: "monsters", Slug: "goblin-guerriero", Name: "Goblin guerriero", Complete: true,
		Fields: map[string]any{
			"armorClass": []any{map[string]any{"value": 15, "armor": []any{map[string]any{"slug": "leather-armor", "name": "Armatura di cuoio"}, map[string]any{"slug": "shield", "name": "Scudo"}}}},
			"hitPoints":  map[string]any{"value": 10, "dice": "3d6"}, "speed": map[string]any{"walk": "9 m"}, "challengeRating": 0.25,
			"actions": []any{
				map[string]any{"name": "Scimitarra", "description": []any{"Tiro per colpire in mischia: +4, portata 1,5 m. Colpito: 5 (1d6 + 2) danni taglienti, più 2 (1d4) danni taglienti se il tiro per colpire è stato effettuato con vantaggio."}, "attackBonus": 4, "damage": []any{map[string]any{"damageDice": "1d6+2", "damageType": map[string]any{"slug": "slashing", "name": "Tagliente"}}, map[string]any{"damageDice": "1d4", "damageType": map[string]any{"slug": "slashing", "name": "Tagliente"}}}},
				map[string]any{"name": "Arco corto", "description": []any{"Tiro per colpire a distanza: +4, gittata 24/96 m. Colpito: 5 (1d6 + 2) danni perforanti, più 2 (1d4) danni perforanti se il tiro per colpire è stato effettuato con vantaggio."}, "attackBonus": 4},
			},
			"bonusActions":  []any{map[string]any{"name": "Fuga agile", "description": []any{"Il goblin effettua l'azione di Disimpegno o Nascondersi."}}},
			"proficiencies": []any{map[string]any{"value": 6, "proficiency": map[string]any{"slug": "skill-stealth", "name": "Abilità: Furtività"}}},
		}}}
	mux := http.NewServeMux()
	mux.Handle("GET /catalog/{resource}/{edition}/{slug}", CatalogDetailByEditionHandler(map[string]CatalogDetailReader{"5.5e": stub}, "5.5e"))
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/catalog/monsters/5.5e/goblin-guerriero", nil))
	article, _, _ := strings.Cut(response.Body.String(), "<pre id=")
	ordered := []string{"Statistiche di combattimento", "CA", "Nel suo turno", "Azione", `href="#azione-0"`, "Scimitarra", `href="#azione-1"`, "Arco corto", "Azione bonus", "Fuga agile", "Il goblin effettua l'azione di Disimpegno o Nascondersi.", "Furtività +6", `id="azione-0"`, "<strong>+4</strong>", "<strong>5 (1d6 + 2)</strong>", `href="/catalog/damage-types/5.5e/slashing">taglienti</a>`, "<strong>2 (1d4)</strong>", "con vantaggio.", `id="azione-1"`}
	assertReadingOrder(t, article, ordered)
	if strings.Contains(article, "1d6+2") || strings.Contains(article, "Per colpire") {
		t.Fatal("rolls repeated after the attack description")
	}
	if strings.Count(article, "Il goblin effettua l'azione di Disimpegno o Nascondersi.") != 1 {
		t.Fatal("bonus action body should appear once")
	}
}

func TestR11LongMonsterKeepsChoicesAndFullTextInReadingOrder(t *testing.T) {
	stub := catalogDetailStub{detail: catalog.Detail{ResourceType: "monsters", Slug: "prova", Name: "Mostro di prova", Complete: true,
		Fields: map[string]any{
			"armorClass":        []any{map[string]any{"value": 14}},
			"hitPoints":         map[string]any{"value": 22, "dice": "4d8+4"},
			"speed":             map[string]any{"walk": "9 m"},
			"specialAbilities":  []any{map[string]any{"name": "Tratto di prova", "description": []any{"Dettaglio completo del tratto."}}},
			"damageResistances": []any{"Fuoco"},
			"actions":           []any{map[string]any{"name": "Azione di prova", "description": []any{"Testo completo dell'azione di prova."}, "attackBonus": 7}},
			"bonusActions":      []any{map[string]any{"name": "Azione bonus di prova", "description": []any{"Testo completo dell'azione bonus."}}},
			"reactions":         []any{map[string]any{"name": "Reazione di prova", "description": []any{"Quando si verifica la condizione di prova, reagisce. Eccezione di prova."}}},
			"proficiencies":     []any{map[string]any{"value": -1, "proficiency": map[string]any{"slug": "skill-stealth", "name": "Abilità: Furtività"}}},
			"description":       []any{"Primo paragrafo descrittivo.", "Secondo paragrafo descrittivo."},
		}}}
	mux := http.NewServeMux()
	mux.Handle("GET /catalog/{resource}/{edition}/{slug}", CatalogDetailByEditionHandler(map[string]CatalogDetailReader{"5.5e": stub}, "5.5e"))
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/catalog/monsters/5.5e/prova", nil))
	article, _, _ := strings.Cut(response.Body.String(), "<pre id=")
	ordered := []string{"Statistiche di combattimento", "CA", "Nel suo turno", "Azione di prova", "Azione bonus di prova", "Testo completo dell'azione bonus.", "Reazione di prova", "Furtività -1", "Testo completo dell'azione di prova.", "Quando si verifica la condizione di prova, reagisce.", "Resistenze ai danni", "Tratto di prova", "Primo paragrafo descrittivo.", "Secondo paragrafo descrittivo."}
	assertReadingOrder(t, article, ordered)
	if strings.Count(article, "Testo completo dell'azione di prova.") != 1 || strings.Count(article, "Testo completo dell'azione bonus.") != 1 {
		t.Fatal("full action bodies should appear once in their timing groups")
	}
}

func TestR12ReactionKeepsItsTriggerAndExceptionsTogether(t *testing.T) {
	stub := catalogDetailStub{detail: catalog.Detail{ResourceType: "monsters", Slug: "fixture", Name: "Mostro", Complete: true,
		Fields: map[string]any{"reactions": []any{map[string]any{
			"name":        "Parata",
			"description": []any{"Quando viene colpito da un attacco, **riduce** i danni.", "Se l'attaccante è invisibile, la reazione non ha effetto."},
		}}}}}
	mux := http.NewServeMux()
	mux.Handle("GET /catalog/{resource}/{edition}/{slug}", CatalogDetailByEditionHandler(map[string]CatalogDetailReader{"5e": stub}, "5e"))
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/catalog/monsters/5e/fixture", nil))
	article, _, _ := strings.Cut(response.Body.String(), "<pre id=")
	entryStart := strings.Index(article, "<strong>Parata</strong>")
	if entryStart < 0 {
		t.Fatalf("reaction entry missing: %s", article)
	}
	entryTail, _, found := strings.Cut(article[entryStart:], "</li>")
	if !found {
		t.Fatalf("reaction entry is not closed: %s", article[entryStart:])
	}
	entry := entryTail
	for _, expected := range []string{"Quando viene colpito", "<strong>riduce</strong>", "Se l'attaccante è invisibile"} {
		if !strings.Contains(entry, expected) {
			t.Errorf("reaction trigger or exception missing from same entry: %q in %s", expected, entry)
		}
	}
}

func TestR13ConditionAndRuleEffectsPrecedeReferences(t *testing.T) {
	for _, tc := range []struct {
		kind, slug, name string
	}{
		{"conditions", "prone", "Prono"},
		{"rules", "combat", "Combattimento"},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			stub := catalogDetailStub{detail: catalog.Detail{ResourceType: tc.kind, Slug: tc.slug, Name: tc.name, Complete: true,
				Fields: map[string]any{
					"description": []any{"Primo contenuto della prova.", "Secondo contenuto della prova.", "Terzo contenuto della prova."},
					"parent":      map[string]any{"slug": "movement", "name": "Movimento"},
				}}}
			mux := http.NewServeMux()
			mux.Handle("GET /catalog/{resource}/{edition}/{slug}", CatalogDetailByEditionHandler(map[string]CatalogDetailReader{"5e": stub}, "5e"))
			response := httptest.NewRecorder()
			mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/catalog/"+tc.kind+"/5e/"+tc.slug, nil))
			article, _, _ := strings.Cut(response.Body.String(), "<pre id=")
			ordered := []string{"Primo contenuto della prova.", "Secondo contenuto della prova.", "Terzo contenuto della prova.", "Movimento"}
			assertReadingOrder(t, article, ordered)
		})
	}
}

func TestR14HeadingOnlyRuleOpensWithChildSections(t *testing.T) {
	stub := catalogDetailStub{detail: catalog.Detail{ResourceType: "rules", Slug: "combattimento", Name: "Combattimento", Complete: true,
		Fields: map[string]any{
			"navigation": map[string]any{
				"children": []any{
					map[string]any{"slug": "movement", "name": "Movimento"},
					map[string]any{"slug": "attacks", "name": "Attacchi"},
				},
				"parent": map[string]any{"slug": "rules", "name": "Regole"},
			},
			"source": "SRD",
		}}}
	mux := http.NewServeMux()
	mux.Handle("GET /catalog/{resource}/{edition}/{slug}", CatalogDetailByEditionHandler(map[string]CatalogDetailReader{"5e": stub}, "5e"))
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/catalog/rules/5e/combattimento", nil))
	body := response.Body.String()
	article, _, _ := strings.Cut(body, "<pre id=")
	for _, expected := range []string{`<h1 id="item-title" class="item-title">Combattimento</h1>`, `href="/catalog/rules/5e/movement"`, "Movimento", `href="/catalog/rules/5e/attacks"`, "Attacchi", `href="/catalog/rules/5e/rules"`, "Regole", "Origine", "SRD"} {
		if !strings.Contains(article, expected) {
			t.Errorf("heading-only rule missing navigable child %q: %s", expected, article)
		}
	}
	movement := strings.Index(article, `href="/catalog/rules/5e/movement"`)
	attacks := strings.Index(article, `href="/catalog/rules/5e/attacks"`)
	parent := strings.Index(article, `href="/catalog/rules/5e/rules"`)
	metadata := strings.Index(article, "Origine")
	if movement >= attacks || attacks >= parent || parent >= metadata {
		t.Fatalf("child sections must lead the parent and metadata: %s", article)
	}
	if strings.Contains(article, `<div class="item-description"></div>`) {
		t.Fatal("heading-only rule rendered an empty prose section")
	}
}

func TestR15AbilityAndSkillLeadWithTheirRelationship(t *testing.T) {
	cases := []struct {
		kind, slug, name string
		fields           map[string]any
		ordered          []string
	}{
		{"ability-scores", "str", "Forza", map[string]any{"fullName": "Forza", "skills": []any{map[string]any{"slug": "athletics", "name": "Atletica"}}, "description": []any{"La Forza misura la potenza fisica."}}, []string{`<dt>Nome completo</dt><dd><span>Forza</span></dd>`, `href="/catalog/skills/5e/athletics"`, "Atletica", "La Forza misura la potenza fisica."}},
		{"skills", "acrobatics", "Acrobazia", map[string]any{"abilityScore": map[string]any{"slug": "dex", "name": "Destrezza"}, "description": []any{"Una prova di Acrobazia mantiene l'equilibrio."}}, []string{`href="/catalog/ability-scores/5e/dex"`, "Destrezza", "Una prova di Acrobazia mantiene l'equilibrio."}},
	}
	for _, tc := range cases {
		t.Run(tc.kind, func(t *testing.T) {
			stub := catalogDetailStub{detail: catalog.Detail{ResourceType: tc.kind, Slug: tc.slug, Name: tc.name, Complete: true, Fields: tc.fields}}
			mux := http.NewServeMux()
			mux.Handle("GET /catalog/{resource}/{edition}/{slug}", CatalogDetailByEditionHandler(map[string]CatalogDetailReader{"5e": stub}, "5e"))
			response := httptest.NewRecorder()
			mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/catalog/"+tc.kind+"/5e/"+tc.slug, nil))
			article, _, _ := strings.Cut(response.Body.String(), "<pre id=")
			assertReadingOrder(t, article, tc.ordered)
		})
	}
}

func TestR16DefinitionsAndLanguageClassificationLeadSecondaryFacts(t *testing.T) {
	for _, tc := range []struct {
		kind, slug, name string
		fields           map[string]any
		order            []string
	}{
		{"damage-types", "fire", "Fuoco", map[string]any{"description": "Il fuoco brucia.", "source": "SRD"}, []string{"Il fuoco brucia.", "Origine"}},
		{"alignments", "lawful-good", "Legale buono", map[string]any{"description": "Agisce secondo legge e bene.", "note": "nota"}, []string{"Agisce secondo legge e bene.", "Nota"}},
		{"languages", "common", "Comune", map[string]any{"type": "standard", "script": "comune", "typicalSpeakers": "umani"}, []string{"Tipo", "standard", "Alfabeto", "comune", "Parlanti tipici"}},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			stub := catalogDetailStub{detail: catalog.Detail{ResourceType: tc.kind, Slug: tc.slug, Name: tc.name, Complete: true, Fields: tc.fields}}
			mux := http.NewServeMux()
			mux.Handle("GET /catalog/{resource}/{edition}/{slug}", CatalogDetailByEditionHandler(map[string]CatalogDetailReader{"5e": stub}, "5e"))
			response := httptest.NewRecorder()
			mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/catalog/"+tc.kind+"/5e/"+tc.slug, nil))
			article, _, _ := strings.Cut(response.Body.String(), "<pre id=")
			assertReadingOrder(t, article, tc.order)
		})
	}
}

func TestR17ClassGainsUseAnAscendingLevelTable(t *testing.T) {
	stub := catalogDetailStub{detail: catalog.Detail{ResourceType: "classes", Slug: "barbarian", Name: "Barbaro", Complete: true,
		Fields: map[string]any{
			"hitDie": 12,
			"progression": map[string]any{"events": []any{
				map[string]any{"level": 2, "grants": map[string]any{"featureIds": []any{"reckless-attack"}}},
				map[string]any{"level": 1, "grants": map[string]any{"featureIds": []any{"rage"}}},
			}, "features": []any{
				map[string]any{"slug": "reckless-attack", "name": "Attacco irruento", "description": []any{"Attacca con rischio."}},
				map[string]any{"slug": "rage", "name": "Ira", "description": []any{"Entri in ira e ottieni benefici."}},
			}},
		}}}
	mux := http.NewServeMux()
	mux.Handle("GET /catalog/{resource}/{edition}/{slug}", CatalogDetailByEditionHandler(map[string]CatalogDetailReader{"5.5e": stub}, "5.5e"))
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/catalog/classes/5.5e/barbarian", nil))
	article, _, _ := strings.Cut(response.Body.String(), "<pre id=")
	for _, expected := range []string{"<dt>Dado vita</dt><dd><span>d12</span>", `<table`, `<th scope="col">Livello</th>`, `href="#class-feature-rage"`, "Ira", `href="#class-feature-reckless-attack"`, "Attacco irruento", "Entri in ira e ottieni benefici."} {
		if !strings.Contains(article, expected) {
			t.Errorf("class progression missing %q: %s", expected, article)
		}
	}
	first := strings.Index(article, "Ira")
	second := strings.Index(article, "Attacco irruento")
	if first < 0 || second < 0 || first >= second {
		t.Fatal("class events were not ordered by level")
	}
}

func TestR18SubclassNamesParentBeforeOrderedFeatures(t *testing.T) {
	stub := catalogDetailStub{detail: catalog.Detail{ResourceType: "subclasses", Slug: "berserker", Name: "Cammino del berserker", Complete: true,
		Fields: map[string]any{
			"class": map[string]any{"slug": "barbarian", "name": "Barbaro"},
			"features": []any{
				map[string]any{"level": 6, "name": "Ritorsione", "description": "Rispondi a un attacco."},
				map[string]any{"level": 3, "name": "Frenesia", "description": "Entri in frenesia."},
			},
		}}}
	mux := http.NewServeMux()
	mux.Handle("GET /catalog/{resource}/{edition}/{slug}", CatalogDetailByEditionHandler(map[string]CatalogDetailReader{"5e": stub}, "5e"))
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/catalog/subclasses/5e/berserker?class_slug=barbarian", nil))
	article, _, _ := strings.Cut(response.Body.String(), "<pre id=")
	ordered := []string{"Barbaro", "Progressione di sottoclasse", "Livello", `<th scope="row">3</th>`, "Frenesia", `<th scope="row">6</th>`, "Ritorsione"}
	assertReadingOrder(t, article, ordered)
}

func TestR19ClassChoicesRemainSeparateFromAutomaticFeatures(t *testing.T) {
	stub := catalogDetailStub{detail: catalog.Detail{ResourceType: "classes", Slug: "barbarian", Name: "Barbaro", Complete: true,
		Fields: map[string]any{"progression": map[string]any{
			"events": []any{
				map[string]any{"level": 1, "type": "class_level", "grants": []any{"barbarian-rage", "barbarian-unarmored-defense"}, "choices": []any{map[string]any{"pool": "skill_proficiencies", "count": 2, "eligibleIds": []any{"athletics", "survival"}, "source": map[string]any{"desc": "Scegli 2 abilità tra Atletica e Sopravvivenza."}}}},
				map[string]any{"level": 3, "type": "class_level", "subclassSlug": "path-of-the-berserker", "grants": []any{"berserker-frenzy"}},
			},
			"features": []any{
				map[string]any{"slug": "barbarian-rage", "name": "Ira", "description": []any{"Descrizione dell'ira."}},
				map[string]any{"slug": "barbarian-unarmored-defense", "name": "Difesa senza armatura", "description": []any{"Descrizione della difesa."}},
				map[string]any{"slug": "berserker-frenzy", "name": "Frenesia", "description": []any{"Descrizione della frenesia."}},
			},
			"subclasses": []any{map[string]any{"slug": "path-of-the-berserker", "name": "Cammino del berserker"}},
		}}}}
	progression := catalogClassProgression(stub.detail.Fields, "5e", "barbarian")
	if len(progression.Rows) < 2 || len(progression.Rows[1].Subclasses) != 1 {
		t.Fatalf("subclass event was not separated: %#v", progression.Rows)
	}
	mux := http.NewServeMux()
	mux.Handle("GET /catalog/{resource}/{edition}/{slug}", CatalogDetailByEditionHandler(map[string]CatalogDetailReader{"5e": stub}, "5e"))
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/catalog/classes/5e/barbarian", nil))
	article, _, _ := strings.Cut(response.Body.String(), "<pre id=")
	ordered := []string{"Benefici automatici", "Benefici di sottoclasse", "Scelte", "Ira", "Difesa senza armatura", "Scegli 2 abilità tra Atletica e Sopravvivenza", `<a href="/catalog/subclasses/5e/path-of-the-berserker?class_slug=barbarian#subclass-feature-berserker-frenzy">Cammino del berserker: Frenesia</a>`}
	assertReadingOrder(t, article, ordered)
	if strings.Count(article, "Scegli 2 abilità tra Atletica e Sopravvivenza") != 1 {
		t.Fatalf("choice must appear once regardless of automatic grants: %s", article)
	}
	subclass := catalogSubclassProgression(map[string]any{
		"class": map[string]any{"slug": "barbarian", "name": "Barbaro"},
		"features": []any{
			map[string]any{"name": "Frenesia", "level": 3, "description": "Descrizione della frenesia."},
			map[string]any{"name": "Privilegio sorgente non incluso nella progressione", "level": 8, "description": "Testo sorgente conservato."},
		},
		"progression": map[string]any{"levels": []any{
			map[string]any{"level": 3, "features": []any{map[string]any{"slug": "berserker-frenzy", "name": "Frenesia", "description": []any{"Descrizione della frenesia."}}}},
		}},
	}, "5.5e")
	if subclass == nil || len(subclass.Features) != 2 || subclass.Features[0].Slug != "subclass-feature-berserker-frenzy" || !strings.Contains(subclass.Features[0].DescriptionHTML, "Descrizione della frenesia.") {
		t.Fatalf("subclass feature anchor does not match class grant link: %#v", subclass)
	}
	if subclass.Features[1].Name != "Privilegio sorgente non incluso nella progressione" || !strings.Contains(subclass.Features[1].DescriptionHTML, "Testo sorgente conservato.") {
		t.Fatalf("source feature absent from progression was lost: %#v", subclass.Features)
	}
	for _, technical := range []string{"skill_proficiencies", "athletics", "survival", ">barbarian-rage<", ">berserker-frenzy<", "<nil>"} {
		if strings.Contains(article, technical) {
			t.Errorf("internal identifier %q leaked into progression: %s", technical, article)
		}
	}
}

func TestR20BackgroundAndFeatLeadWithEligibilityAndBenefits(t *testing.T) {
	startingEquipment := map[string]any{"options": []any{
		map[string]any{
			"choose":      1,
			"description": "A scelta tra A e B: opzioni equipaggiamento; o monete",
			"from": map[string]any{"optionSetType": "options_array", "options": []any{
				map[string]any{"items": []any{
					map[string]any{"count": 1, "of": map[string]any{"name": "Scorte da calligrafo", "slug": "calligraphers-supplies"}, "optionType": "counted_reference"},
					map[string]any{"count": 1, "of": map[string]any{"name": "Libro", "note": "Preghiere", "slug": "book"}, "optionType": "counted_reference"},
					map[string]any{"count": 1, "of": map[string]any{"name": "Simboli sacri", "slug": "holy-symbols"}, "optionType": "counted_reference"},
					map[string]any{"count": 10, "of": map[string]any{"name": "Pergamena", "slug": "parchment"}, "optionType": "counted_reference"},
					map[string]any{"count": 1, "of": map[string]any{"name": "Tunica", "slug": "robe"}, "optionType": "counted_reference"},
					map[string]any{"count": 8, "optionType": "money", "unit": "mo"},
				}, "optionType": "multiple"},
				map[string]any{"count": 50, "optionType": "money", "unit": "mo"},
			}},
		},
	}}
	cases := []struct {
		kind, slug, name string
		fields           map[string]any
		order            []string
		forbidden        []string
	}{
		{
			kind: "backgrounds", slug: "acolyte", name: "Accolito",
			fields: map[string]any{
				"benefits": map[string]any{
					"abilityScores": []any{map[string]any{"name": "INT", "slug": "int"}, map[string]any{"name": "SAG", "slug": "wis"}, map[string]any{"name": "CAR", "slug": "cha"}},
					"feat":          map[string]any{"name": "Iniziato alla magia", "note": "Chierico", "slug": "magic-initiate"},
					"proficiencies": []any{map[string]any{"name": "Abilità: Intuizione", "slug": "skill-insight"}, map[string]any{"name": "Abilità: Religione", "slug": "skill-religion"}, map[string]any{"name": "Strumento: Scorte da calligrafo", "slug": "tool-calligraphers-supplies"}},
				},
				"startingEquipment": startingEquipment,
			},
			order:     []string{"Accolito", "Benefici", "Iniziato alla magia", "Equipaggiamento iniziale", "Scegli 1", "1 × Scorte da calligrafo", "Libro (Preghiere)", "10 × Pergamena", "8 mo", "50 mo"},
			forbidden: []string{"counted_reference", "optionType", "optionSetType", "Numero", "Di", "money", "multiple"},
		},
		{
			kind: "feats", slug: "alert", name: "Allerta",
			fields: map[string]any{"description": []any{"Il personaggio ottiene i seguenti benefici. **Competenza in iniziativa.** Quando tiri per l'iniziativa, puoi aggiungere il bonus di competenza del personaggio al risultato del tiro."}, "type": "origin"},
			order:  []string{"Allerta", "Tipo", "di origine", "Il personaggio ottiene i seguenti benefici"}, forbidden: []string{"<span>origin</span>"},
		},
		{
			kind: "feats", slug: "grappler", name: "Lottatore",
			fields: map[string]any{
				"prerequisites": map[string]any{
					"required": []any{map[string]any{"minimumLevel": 4}},
					"options": map[string]any{"choose": 1, "description": "Forza o Destrezza 13+", "from": map[string]any{"optionSetType": "options_array", "options": []any{
						map[string]any{"abilityScore": map[string]any{"name": "FOR", "slug": "str"}, "minimumScore": 13, "optionType": "score_prerequisite"},
						map[string]any{"abilityScore": map[string]any{"name": "DES", "slug": "dex"}, "minimumScore": 13, "optionType": "score_prerequisite"},
					}}, "type": "ability-scores"},
				},
				"description": []any{"Il personaggio ottiene i seguenti benefici. Incremento dei punteggi di caratteristica."},
			},
			order: []string{"Lottatore", "Prerequisiti", "Livello minimo", "Scegli 1: Forza o Destrezza 13+", "Il personaggio ottiene i seguenti benefici"}, forbidden: []string{"score_prerequisite", "Tipo di opzione"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.kind, func(t *testing.T) {
			stub := catalogDetailStub{detail: catalog.Detail{ResourceType: tc.kind, Slug: tc.slug, Name: tc.name, Complete: true, Fields: tc.fields}}
			mux := http.NewServeMux()
			mux.Handle("GET /catalog/{resource}/{edition}/{slug}", CatalogDetailByEditionHandler(map[string]CatalogDetailReader{"5.5e": stub}, "5.5e"))
			response := httptest.NewRecorder()
			mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/catalog/"+tc.kind+"/5.5e/"+tc.slug, nil))
			article, _, _ := strings.Cut(response.Body.String(), "<pre id=")
			assertReadingOrder(t, article, tc.order)
			for _, technical := range tc.forbidden {
				if strings.Contains(article, technical) {
					t.Errorf("technical choice/prerequisite label %q leaked: %s", technical, article)
				}
			}
			if tc.slug == "grappler" && !strings.Contains(article, "<li><span>Forza 13+</span></li><li><span>Destrezza 13+</span></li>") {
				t.Errorf("feat prerequisite alternatives are not distinct readable choices: %s", article)
			}
		})
	}
}

func TestR21AncestryPagesLeadWithSizeSpeedAndTraits(t *testing.T) {
	readers := map[string]CatalogDetailReader{
		"5e": catalogDetailStub{detail: catalog.Detail{ResourceType: "races", Slug: "dwarf", Name: "Nano", Complete: true, Fields: map[string]any{
			"abilityBonuses":  map[string]any{"granted": []any{map[string]any{"abilityScore": map[string]any{"name": "COS", "slug": "con"}, "bonus": 2}}},
			"characteristics": map[string]any{"age": "Vivono in media 350 anni.", "alignment": "La maggior parte dei nani è legale.", "size": "Medium", "sizeDescription": "Un nano è alto da 1,2 a 1,5 metri.", "sizeType": "Medium"},
			"languages":       map[string]any{"description": "Parla Comune e Nanico."}, "speed": 25,
			"subraces": []any{map[string]any{"name": "Nano delle colline", "slug": "hill-dwarf"}},
			"traits":   []any{map[string]any{"name": "Scurovisione", "slug": "darkvision"}, map[string]any{"name": "Resilienza nanica", "slug": "dwarven-resilience"}},
		}}},
		"5.5e": catalogDetailStub{detail: catalog.Detail{ResourceType: "species", Slug: "dragonborn", Name: "Dragonide", Complete: true, Fields: map[string]any{
			"size": map[string]any{"fixed": "Media"}, "speed": 30,
			"subspecies": []any{map[string]any{"name": "Antenato draconico: Nero", "slug": "draconic-ancestor-black"}},
			"traits":     []any{map[string]any{"name": "Discendenza draconica", "slug": "draconic-ancestry"}, map[string]any{"name": "Scurovisione (18 metri)", "slug": "darkvision"}},
		}}},
	}
	mux := http.NewServeMux()
	mux.Handle("GET /catalog/{resource}/{edition}/{slug}", CatalogDetailByEditionHandler(readers, "5.5e"))
	for _, tc := range []struct {
		kind, edition, slug string
		order, unique       []string
	}{
		{"races", "5e", "dwarf", []string{"<dt>Taglia</dt>", "<dt>Velocità</dt>", "<dt>Tratti</dt>", "<dt>Caratteristiche</dt>", "<dt>Età</dt>"}, []string{"Resilienza nanica"}},
		{"species", "5.5e", "dragonborn", []string{"<dt>Taglia</dt>", "<dt>Velocità</dt>", "<dt>Tratti</dt>", "<h2>Sottospecie</h2>"}, []string{"Discendenza draconica"}},
	} {
		t.Run(tc.edition, func(t *testing.T) {
			response := httptest.NewRecorder()
			mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/catalog/"+tc.kind+"/"+tc.edition+"/"+tc.slug, nil))
			article, _, _ := strings.Cut(response.Body.String(), "<pre id=")
			assertReadingOrder(t, article, tc.order)
			for _, fact := range tc.unique {
				if strings.Count(article, fact) != 1 {
					t.Errorf("ancestry fact %q should appear once", fact)
				}
			}
		})
	}
}

func TestR22ProficiencyScopeAndCategoryMembersLeadRelatedFacts(t *testing.T) {
	cases := []struct {
		kind, slug, name string
		fields           map[string]any
		links            []string
		order            []string
	}{
		{"proficiencies", "light-armor", "Armature leggere", map[string]any{
			"subject": map[string]any{"kind": "equipment-categories", "reference": map[string]any{"slug": "light-armor", "name": "Armature leggere"}},
			"classes": []any{map[string]any{"slug": "fighter", "name": "Guerriero"}},
		}, []string{`href="/catalog/equipment-categories/5.5e/light-armor">Armature leggere`, `href="/catalog/classes/5.5e/fighter">Guerriero`}, []string{`<dt>Ambito</dt>`, `href="/catalog/equipment-categories/5.5e/light-armor"`, `<dt>Classi</dt>`, `href="/catalog/classes/5.5e/fighter"`}},
		{"equipment-categories", "adventuring-gear", "Equipaggiamento d'avventura", map[string]any{
			"equipment": []any{map[string]any{"slug": "acid", "name": "Acido"}, map[string]any{"slug": "backpack", "name": "Zaino"}},
		}, []string{`href="/catalog/equipment/5.5e/acid">Acido`, `href="/catalog/equipment/5.5e/backpack">Zaino`}, []string{`<dt>Equipaggiamento</dt>`, `href="/catalog/equipment/5.5e/acid"`, `href="/catalog/equipment/5.5e/backpack"`}},
	}
	for _, tc := range cases {
		t.Run(tc.kind, func(t *testing.T) {
			stub := catalogDetailStub{detail: catalog.Detail{ResourceType: tc.kind, Slug: tc.slug, Name: tc.name, Complete: true, Fields: tc.fields}}
			mux := http.NewServeMux()
			mux.Handle("GET /catalog/{resource}/{edition}/{slug}", CatalogDetailByEditionHandler(map[string]CatalogDetailReader{"5.5e": stub}, "5.5e"))
			response := httptest.NewRecorder()
			mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/catalog/"+tc.kind+"/5.5e/"+tc.slug, nil))
			article, _, _ := strings.Cut(response.Body.String(), "<pre id=")
			for _, link := range tc.links {
				if !strings.Contains(article, link) {
					t.Errorf("missing related catalog link %q", link)
				}
			}
			assertReadingOrder(t, article, tc.order)
		})
	}
}

func TestR23PurposeAndPriceLeadEquipmentAndPoisons(t *testing.T) {
	cases := []struct {
		kind, slug, name, purpose, cost string
		fields                          map[string]any
	}{
		{"equipment", "acid", "Acido", "Quando il personaggio effettua un'azione di Attacco", "25 mo", map[string]any{"description": "Quando il personaggio effettua un'azione di Attacco, puoi sostituire uno dei suoi attacchi con il lancio di una fiala di acido.", "cost": map[string]any{"quantity": 25, "unit": "mo"}, "weight": 1}},
		{"poisons", "assassins-blood", "Sangue dell'assassino", "Una creatura vittima del veleno sangue dell'assassino", "150", map[string]any{"description": "Una creatura vittima del veleno sangue dell'assassino deve effettuare un tiro salvezza su Costituzione con CD 10.", "cost": 150, "type": "ingested"}},
		{"poisons", "assassins-blood", "Sangue dell'assassino", "Una creatura vittima del veleno sangue dell'assassino", "150 gp", map[string]any{"description": "Una creatura vittima del veleno sangue dell'assassino deve effettuare un tiro salvezza su Costituzione con CD 10.", "cost": 150, "costUnit": "gp", "type": "ingested"}},
	}
	for _, tc := range cases {
		t.Run(tc.kind, func(t *testing.T) {
			stub := catalogDetailStub{detail: catalog.Detail{ResourceType: tc.kind, Slug: tc.slug, Name: tc.name, Complete: true, Fields: tc.fields}}
			mux := http.NewServeMux()
			mux.Handle("GET /catalog/{resource}/{edition}/{slug}", CatalogDetailByEditionHandler(map[string]CatalogDetailReader{"5e": stub}, "5e"))
			response := httptest.NewRecorder()
			mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/catalog/"+tc.kind+"/5e/"+tc.slug, nil))
			article, _, _ := strings.Cut(response.Body.String(), "<pre id=")
			purpose, cost := strings.Index(article, tc.purpose), strings.Index(article, "<dt>Costo</dt><dd><span>"+tc.cost+"</span>")
			if purpose < 0 || cost < 0 || purpose >= cost {
				t.Fatalf("purpose and price are not shown together before secondary fields: %s", article)
			}
			if strings.Contains(article, "Cost Unit") || strings.Contains(article, "costUnit") {
				t.Fatal("explicit unit was duplicated as a technical detail")
			}
		})
	}
}

func TestR24MagicItemEffectAndAttunementPrecedeRarity(t *testing.T) {
	stub := catalogDetailStub{detail: catalog.Detail{ResourceType: "magic-items", Slug: "cloak-of-protection", Name: "Mantello della protezione", Complete: true,
		Fields: map[string]any{"description": []any{"Oggetto meraviglioso", "Finché il personaggio indossa questo mantello riceve un bonus di +1 alla Classe Armatura e ai tiri salvezza."}, "attunement": map[string]any{"required": true}, "rarity": map[string]any{"name": "Non comune"}, "variants": []any{}}}}
	mux := http.NewServeMux()
	mux.Handle("GET /catalog/{resource}/{edition}/{slug}", CatalogDetailByEditionHandler(map[string]CatalogDetailReader{"5.5e": stub}, "5.5e"))
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/catalog/magic-items/5.5e/cloak-of-protection", nil))
	article, _, _ := strings.Cut(response.Body.String(), "<pre id=")
	ordered := []string{"Mantello della protezione", "Finché il personaggio indossa questo mantello", "Sintonia", "Richiede sintonia", "Rarità", "Non comune"}
	assertReadingOrder(t, article, ordered)
	if strings.Contains(article, "required") {
		t.Fatal("technical protobuf field should not appear as the attunement label")
	}
}

func TestR24AttunementKeepsFalseAndSuppliedRestrictionDistinct(t *testing.T) {
	cases := []struct {
		name, slug, expected string
		attunement           map[string]any
	}{
		{"Oggetto senza sintonia", "without-attunement", "Non richiede sintonia", map[string]any{"required": false}},
		{"Oggetto con requisito", "restricted-attunement", "Richiede sintonia: requisito specifico fornito", map[string]any{"required": true, "restriction": "requisito specifico fornito"}},
	}
	for _, tc := range cases {
		t.Run(tc.slug, func(t *testing.T) {
			stub := catalogDetailStub{detail: catalog.Detail{ResourceType: "magic-items", Slug: tc.slug, Name: tc.name, Complete: true,
				Fields: map[string]any{"description": []any{"Un effetto fornito dal test."}, "attunement": tc.attunement, "rarity": map[string]any{"name": "Non comune"}}}}
			mux := http.NewServeMux()
			mux.Handle("GET /catalog/{resource}/{edition}/{slug}", CatalogDetailByEditionHandler(map[string]CatalogDetailReader{"5.5e": stub}, "5.5e"))
			response := httptest.NewRecorder()
			mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/catalog/magic-items/5.5e/"+tc.slug, nil))
			article, _, _ := strings.Cut(response.Body.String(), "<pre id=")
			if !strings.Contains(article, tc.expected) || strings.Contains(article, "<dt>Required</dt>") || strings.Contains(article, "<dt>Restriction</dt>") {
				t.Fatalf("attunement state was lost or exposed technical fields: %s", article)
			}
		})
	}
}

func TestR28NestedEquipmentDetailsUseReadableItalianLabels(t *testing.T) {
	stub := catalogDetailStub{detail: catalog.Detail{ResourceType: "equipment", Slug: "lance", Name: "Lancia", Complete: true,
		Fields: map[string]any{"weapon": map[string]any{
			"damage": map[string]any{
				"damageDice": "1d8",
				"damageType": map[string]any{"slug": "piercing", "name": "Perforante"},
			},
			"range":      map[string]any{"normal": 6, "long": 18},
			"properties": []any{map[string]any{"slug": "thrown", "name": "Da lancio"}},
		}}}}
	mux := http.NewServeMux()
	mux.Handle("GET /catalog/{resource}/{edition}/{slug}", CatalogDetailByEditionHandler(map[string]CatalogDetailReader{"5e": stub}, "5e"))
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/catalog/equipment/5e/lance", nil))
	body := response.Body.String()
	articleStart := strings.Index(body, "<article")
	if articleStart < 0 {
		t.Fatalf("equipment article missing: %s", body)
	}
	fieldsStart := strings.Index(body[articleStart:], `<dl class="catalog-detail-fields">`)
	if fieldsStart < 0 {
		t.Fatalf("equipment details missing: %s", body[articleStart:])
	}
	article, _, _ := strings.Cut(body[articleStart+fieldsStart:], `<div class="catalog-detail-copy-actions">`)
	for _, expected := range []string{"Danni", "<strong>1d8</strong>", `href="/catalog/damage-types/5e/piercing">Perforante`, "Gittata", "Normale", "6", "Lunga", "18", "Proprietà", "Da lancio"} {
		if !strings.Contains(article, expected) {
			t.Errorf("equipment detail missing translated label or value %q: %s", expected, article)
		}
	}
	for _, technical := range []string{"weapon", "damageDice", "damageType", "properties", "map[", "{"} {
		if strings.Contains(article, technical) {
			t.Errorf("technical key or object syntax %q leaked into reader: %s", technical, article)
		}
	}
}

func TestCatalogDetailRouteRendersTypedMonsterAndNaturalJSONExport(t *testing.T) {
	stub := catalogDetailStub{detail: catalog.Detail{
		ResourceType: "monsters", Slug: "ghoul", Name: "Ghoul", Complete: true,
		Fields: map[string]any{
			"slug": "ghoul", "name": "Ghoul", "type": "undead", "size": "Media", "challengeRating": 1,
			"xp": "200", "hitPoints": map[string]any{"value": 22}, "damageResistances": []any{"necrotic"},
		},
	}}
	mux := http.NewServeMux()
	mux.Handle("GET /catalog/{resource}/{edition}/{slug}", CatalogDetailByEditionHandler(map[string]CatalogDetailReader{"5e": stub}, "5e"))
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/catalog/monsters/5e/ghoul", nil))

	if response.Code != http.StatusOK {
		t.Fatalf("detail route returned %d: %s", response.Code, response.Body.String())
	}
	body := html.UnescapeString(response.Body.String())
	if !strings.Contains(body, "undead") || !strings.Contains(body, "necrotic") || !strings.Contains(body, `data-copy-catalog="json"`) {
		t.Fatalf("typed Monster attributes or export missing: %s", response.Body.String())
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(renderedPreContent(t, body, "catalog-json")), &got); err != nil {
		t.Fatal(err)
	}
	if got["slug"] != "ghoul" || got["challengeRating"] != float64(1) || got["damageResistances"].([]any)[0] != "necrotic" {
		t.Fatalf("JSON export did not contain natural Monster properties: %#v", got)
	}
}

func TestCatalogDetailRouteBuildsMarkdownExportFromCompleteNestedFields(t *testing.T) {
	stub := catalogDetailStub{detail: catalog.Detail{
		ResourceType: "spells",
		Slug:         "fireball",
		Name:         "Palla di fuoco",
		Fields: map[string]any{
			"slug":        "fireball",
			"name":        "Palla di fuoco",
			"range":       "45 m",
			"description": "Una frase accentata.\n\nSeconda riga.",
			"entries": []any{
				map[string]any{"name": "Primo colpo", "damage": []any{"2d6", "2d8"}},
				map[string]any{"name": "Secondo colpo", "damage": []any{"3d6"}},
			},
		},
		Complete: true,
	}}
	mux := http.NewServeMux()
	mux.Handle("GET /catalog/{resource}/{edition}/{slug}", CatalogDetailByEditionHandler(map[string]CatalogDetailReader{"5.5e": stub}, "5.5e"))
	request := httptest.NewRequest(http.MethodGet, "/catalog/spells/5.5e/fireball", nil)
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("detail route returned %d: %s", response.Code, response.Body.String())
	}
	body := response.Body.String()
	if !strings.Contains(body, `data-copy-catalog="markdown"`) {
		t.Fatal("complete detail did not render the Markdown export button")
	}
	markdown := renderedPreContent(t, body, "catalog-markdown")
	for _, expected := range []string{
		"# Palla di fuoco",
		"## Range\n\n45 m",
		"## Entries\n\n```json",
		`"damage"`,
		"2d6",
		"2d8",
		"3d6",
		"## Description\n\nUna frase accentata.\n\nSeconda riga.",
	} {
		if !strings.Contains(markdown, expected) {
			t.Errorf("Markdown export is missing %q in %q", expected, markdown)
		}
	}
	if strings.Count(markdown, `"damage"`) != 2 {
		t.Errorf("Markdown export omitted a repeated nested field: %q", markdown)
	}
}

func TestCatalogDetailRouteRendersArrayDescriptionAsReadableParagraphs(t *testing.T) {
	firstParagraph := "Una scia di luce brillante parte dall'indice dell'incantatore e sfreccia fino a un punto a sua scelta entro gittata."
	secondParagraph := "Il fuoco si diffonde oltre gli angoli e incendia ogni oggetto infiammabile nell'area."
	stub := catalogDetailStub{detail: catalog.Detail{
		ResourceType: "spells",
		Slug:         "fireball",
		Name:         "Palla di fuoco",
		Fields: map[string]any{
			"slug":        "fireball",
			"name":        "Palla di fuoco",
			"description": []any{firstParagraph, secondParagraph},
			"range":       "45 metri",
		},
		Complete: true,
	}}
	mux := http.NewServeMux()
	mux.Handle("GET /catalog/{resource}/{edition}/{slug}", CatalogDetailByEditionHandler(map[string]CatalogDetailReader{"5e": stub}, "5e"))
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/catalog/spells/5e/fireball", nil))

	if response.Code != http.StatusOK {
		t.Fatalf("detail route returned %d: %s", response.Code, response.Body.String())
	}
	body := html.UnescapeString(response.Body.String())
	if !strings.Contains(body, firstParagraph) || !strings.Contains(body, secondParagraph) {
		t.Fatalf("detail page omitted a description paragraph: %s", response.Body.String())
	}
	markdown := renderedPreContent(t, body, "catalog-markdown")
	wantDescription := "## Description\n\n" + firstParagraph + "\n\n" + secondParagraph
	if !strings.Contains(markdown, wantDescription) {
		t.Fatalf("Markdown description = %q, want paragraphs %q", markdown, wantDescription)
	}
}

func TestCatalogDetailRouteBuildsJSONExportFromCompleteNestedFields(t *testing.T) {
	fields := map[string]any{
		"slug": "fireball",
		"name": "Palla di fuoco",
		"descriptionParagraphs": []any{
			"Prima riga.",
			"Seconda riga, accento è.",
		},
		"components": []any{"V", "S"},
		"saveDc":     float64(17),
		"entries": []any{
			map[string]any{"name": "Primo colpo", "damage": []any{"2d6", "2d8"}},
			map[string]any{"name": "Secondo colpo", "damage": []any{"3d6"}},
		},
	}
	stub := catalogDetailStub{detail: catalog.Detail{ResourceType: "spells", Slug: "fireball", Name: "Palla di fuoco", Fields: fields, Complete: true}}
	mux := http.NewServeMux()
	mux.Handle("GET /catalog/{resource}/{edition}/{slug}", CatalogDetailByEditionHandler(map[string]CatalogDetailReader{"5.5e": stub}, "5.5e"))
	request := httptest.NewRequest(http.MethodGet, "/catalog/spells/5.5e/fireball", nil)
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("detail route returned %d: %s", response.Code, response.Body.String())
	}
	body := response.Body.String()
	if !strings.Contains(body, `data-copy-catalog="json"`) {
		t.Fatal("complete detail did not render the JSON export button")
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(renderedPreContent(t, body, "catalog-json")), &got); err != nil {
		t.Fatalf("JSON export is invalid: %v", err)
	}
	if !reflect.DeepEqual(got, fields) {
		t.Errorf("JSON export = %#v, want %#v", got, fields)
	}
}

func renderedPreContent(t *testing.T, body, id string) string {
	t.Helper()
	startToken := `<pre id="` + id + `" hidden>`
	start := strings.Index(body, startToken)
	if start < 0 {
		t.Fatalf("rendered page is missing %s", startToken)
	}
	start += len(startToken)
	end := strings.Index(body[start:], "</pre>")
	if end < 0 {
		t.Fatalf("rendered page has an unterminated %s block", id)
	}
	return html.UnescapeString(body[start : start+end])
}

func TestCatalogPageRendersNestedValuesAsItalianFields(t *testing.T) {
	stub := catalogDetailStub{detail: catalog.Detail{
		ResourceType: "spells", Slug: "fireball", Name: "Palla di fuoco", Complete: true,
		Fields: map[string]any{
			"level":       float64(0),
			"casting":     map[string]any{"time": "1 azione", "ritual": false},
			"targeting":   map[string]any{"range": "45 m"},
			"higherLevel": []any{"Prima <nota>", "Seconda nota"},
		},
	}}
	mux := http.NewServeMux()
	mux.Handle("GET /catalog/{resource}/{edition}/{slug}", CatalogDetailByEditionHandler(map[string]CatalogDetailReader{"5e": stub}, "5e"))
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/catalog/spells/5e/fireball", nil))
	body := response.Body.String()
	for _, text := range []string{"Incantesimo · 2014", "Livello", ">0<", "Tempo di lancio", ">1 azione<", "Gittata", ">45 m<", "Rituale", ">No<", "Prima &lt;nota&gt;", "Seconda nota"} {
		if !strings.Contains(body, text) {
			t.Errorf("missing readable property %q", text)
		}
	}
	if strings.Contains(body, "<dd><pre>") || strings.Contains(body, "Prima <nota>") {
		t.Error("nested values should render as escaped text")
	}
}

func TestS04CatalogReferenceDestinations(t *testing.T) {
	ref := map[string]any{"slug": "target", "name": "Nome <locale>", "note": "Nota editoriale"}
	for _, tc := range []struct {
		kind, field string
		value       any
		target      string
	}{
		{"proficiencies", "subject", map[string]any{"kind": "equipment-categories", "reference": ref}, "equipment-categories"},
		{"equipment-categories", "equipment", []any{map[string]any{"kind": "magic-items", "reference": ref}}, "magic-items"},
		{"spells", "classes", []any{ref}, "classes"},
		{"monsters", "actions", []any{map[string]any{"damage": []any{map[string]any{"damageType": ref}}}}, "damage-types"},
		{"skills", "abilityScore", ref, "ability-scores"},
		{"rules", "navigation", map[string]any{"parent": ref}, "rules"},
		{"classes", "progression", map[string]any{"subclassReferences": []any{ref}}, "subclasses"},
		{"spells", "subclasses", []any{ref}, ""},
		{"proficiencies", "subject", map[string]any{"kind": "../unsupported", "reference": ref}, ""},
	} {
		t.Run(tc.kind+"/"+tc.field, func(t *testing.T) {
			stub := catalogDetailStub{detail: catalog.Detail{ResourceType: tc.kind, Slug: "origin", Name: "Scheda",
				Fields: map[string]any{tc.field: tc.value}, Complete: true}}
			mux := http.NewServeMux()
			mux.Handle("GET /catalog/{resource}/{edition}/{slug}", CatalogDetailByEditionHandler(map[string]CatalogDetailReader{"5e": stub}, "5.5e"))
			response := httptest.NewRecorder()
			mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/catalog/"+tc.kind+"/5e/origin", nil))
			visible, _, _ := strings.Cut(response.Body.String(), "<pre id=")
			if !strings.Contains(visible, "Nome &lt;locale&gt;") || !strings.Contains(visible, "Nota editoriale") {
				t.Fatal("reference lost its name or note")
			}
			if tc.target == "" {
				if strings.Contains(visible, `href="/catalog/`) {
					t.Error("reference without verified destination was linked")
				}
				return
			}
			want := "/catalog/" + tc.target + "/5e/target"
			if tc.target == "subclasses" {
				want += "?class_slug=origin"
			}
			if !strings.Contains(visible, `href="`+want+`"`) {
				t.Errorf("missing link to %s", want)
			}
		})
	}
}

func TestMonsterImagePathOnlyBelongsToTheExport(t *testing.T) {
	const path = "/api/images/monsters/goblin-warrior-NYI.png"
	detail := catalog.Detail{ResourceType: "monsters", Slug: "goblin-warrior", Complete: true, Fields: map[string]any{"image": path, "xp": 50}}
	page := catalogDetailPageData(detail, "5.5e")
	if !strings.Contains(page.JSON, path) || !strings.Contains(page.Markdown, path) {
		t.Error("lost the original image metadata in an export")
	}
	for _, row := range page.Fields {
		if row.Value == path {
			t.Errorf("the reader displays a raw API path under %q", row.Label)
		}
	}
}

func TestReaderOmitsEmptyVariantGroups(t *testing.T) {
	fields := (catalogPage{kind: "magic-items"}).fields(map[string]any{
		"variants": []any{}, "note": " ", "details": map[string]any{"slug": ""},
		"quantity": 0, "required": false,
	}, true)
	if len(fields) != 2 || fields[0].Value != "0" || fields[1].Value != "No" {
		t.Errorf("expected only the supplied count and requirement, got %#v", fields)
	}
}

func TestStandaloneSpellShowsResolutionThenCompactCastingDetails(t *testing.T) {
	stub := catalogDetailStub{detail: catalog.Detail{ResourceType: "spells", Slug: "fireball", Name: "Palla di fuoco", Complete: true,
		Fields: map[string]any{
			"level": 3, "school": map[string]any{"slug": "evocation", "name": "Invocazione"}, "targeting": map[string]any{"range": "45 metri"},
			"casting":  map[string]any{"time": "azione", "ritual": false, "components": map[string]any{"codes": []any{"V", "S", "M"}, "material": "un batuffolo di zolfo", "note": "dato extra"}, "extra": "dato mantenuto"},
			"duration": map[string]any{"text": "istantanea", "concentration": false, "note": "nota sulla durata"},
			"classes":  []any{map[string]any{"name": "Mago"}}, "description": "Il testo completo dell'incantesimo.",
			"effects": map[string]any{
				"savingThrow": map[string]any{"dcType": map[string]any{"name": "DES"}, "dcSuccess": "half"},
				"damage":      []any{map[string]any{"damageType": map[string]any{"name": "Fuoco"}, "damageAtSlotLevel": map[string]any{"3": "8d6"}}},
			},
		}}}
	mux := http.NewServeMux()
	mux.Handle("GET /catalog/{resource}/{edition}/{slug}", CatalogDetailByEditionHandler(map[string]CatalogDetailReader{"5.5e": stub}, "5.5e"))
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/catalog/spells/5.5e/fireball", nil))
	article, _, _ := strings.Cut(response.Body.String(), "<pre id=")
	ordered := []string{"Livello", ">3<", "Invocazione", "Concentrazione", ">No<", "Rituale", "Risoluzione", "Gittata", "45 metri", "Tempo di lancio", "<dd><span>azione</span>", "Il testo completo dell'incantesimo.", `<h2 id="spell-casting-title">Lancio</h2>`, "Componenti", "V, S, M", "un batuffolo di zolfo", "istantanea"}
	assertReadingOrder(t, article, ordered)
	for _, legacy := range []string{"Sigle", "Bersaglio"} {
		if strings.Contains(article, legacy) {
			t.Errorf("legacy nested spell layout %q remains", legacy)
		}
	}
	for _, extra := range []string{"dato extra", "dato mantenuto", "nota sulla durata"} {
		if !strings.Contains(article, extra) {
			t.Errorf("unconsumed API detail %q was dropped", extra)
		}
	}
	if !strings.Contains(article, "Classi") || !strings.Contains(article, "Mago") {
		t.Error("spell class references were lost")
	}
}

func TestSubclassProgressionDoesNotRepeatRawMarkdown(t *testing.T) {
	detail := catalog.Detail{ResourceType: "subclasses", Slug: "champion", Name: "Campione", Complete: true, Fields: map[string]any{
		"class": map[string]any{"slug": "fighter", "name": "Guerriero"},
		"progression": map[string]any{"levels": []any{map[string]any{"level": 18, "features": []any{
			map[string]any{"slug": "survivor", "name": "Sopravvissuto", "description": []any{"**Sfuggire alla morte.** Disponi di vantaggio."}},
		}}}},
		"summary": "Una breve introduzione.",
	}}
	data := catalogDetailPageData(detail, "5.5e")
	if data.SubclassProgression == nil || !strings.Contains(data.SubclassProgression.Features[0].DescriptionHTML, "<strong>Sfuggire alla morte.</strong>") {
		t.Fatal("missing rendered feature")
	}
	if len(data.Fields) != 1 || data.Fields[0].Value != "Una breve introduzione." {
		t.Fatal("the reader repeated the structured progression in its trailing fields")
	}
	if !strings.Contains(data.JSON, "**Sfuggire alla morte.**") {
		t.Fatal("lost original progression in the export")
	}
}

func TestR29SpellWithoutDamageRulingOpensWithTheEffect(t *testing.T) {
	for _, tc := range []struct {
		name, spell string
		effects     map[string]any
	}{
		{"Blocca persone", "Il bersaglio rimane paralizzato se fallisce il tiro.", map[string]any{
			"savingThrow": map[string]any{"dcType": map[string]any{"name": "SAG", "slug": "wis"}, "dcSuccess": "none"},
		}},
		{"Dardo di fuoco", "Al colpo, infliggi 1d10 danni da fuoco.", map[string]any{"attackType": "ranged"}},
		{"Scudo", "Ottieni un bonus di +5 alla CA.", nil},
	} {
		fields := map[string]any{"description": []any{tc.spell}, "casting": map[string]any{"time": "azione"}}
		if tc.effects != nil {
			fields["effects"] = tc.effects
		}
		stub := catalogDetailStub{detail: catalog.Detail{ResourceType: "spells", Slug: "spell", Name: tc.name, Complete: true, Fields: fields}}
		mux := http.NewServeMux()
		mux.Handle("GET /catalog/{resource}/{edition}/{slug}", CatalogDetailByEditionHandler(map[string]CatalogDetailReader{"5.5e": stub}, "5.5e"))
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/catalog/spells/5.5e/spell", nil))
		visible, _, _ := strings.Cut(response.Body.String(), "<pre id=")
		_, article, _ := strings.Cut(visible, "<article ")
		start := strings.Index(article, tc.spell)
		if start < 0 || strings.Index(article, "Tempo di lancio") <= start || strings.Count(article, tc.spell) != 1 || strings.Contains(article, "Fallito") {
			t.Errorf("%s must show its actual effect once before casting facts without a fabricated damage table", tc.name)
		}
	}
}

func TestR30SpellWithSpecialSaveKeepsItsConditions(t *testing.T) {
	source := catalog.Detail{ResourceType: "spells", Slug: "special", Name: "Prova", Complete: true, Fields: map[string]any{
		"level": 8, "description": "I danni si applicano comunque.",
		"effects": map[string]any{
			"savingThrow": map[string]any{"dcType": map[string]any{"name": "INT", "slug": "int"}, "dcSuccess": "other", "description": "Il tiro decide soltanto la perdita di memoria."},
			"damage":      []any{map[string]any{"damageAtSlotLevel": map[string]any{"8": "4d6"}}},
		},
	}}
	page := catalogDetailPageData(source, "5e")
	if page.SpellResolution != nil {
		t.Fatalf("conditional save was reduced to a damage table: %+v", page.SpellResolution)
	}
	body, err := json.Marshal(page.Fields)
	if err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{"4d6", "Il tiro decide soltanto la perdita di memoria."} {
		if !strings.Contains(string(body), value) {
			t.Errorf("special save lost %q", value)
		}
	}
}

func TestR31SpellSaveNamesItsAbilityInFull(t *testing.T) {
	for _, tc := range []struct{ slug, name, want string }{
		{"str", "FOR", "Forza"}, {"dex", "DES", "Destrezza"},
		{"con", "COS", "Costituzione"}, {"int", "INT", "Intelligenza"},
		{"wis", "SAG", "Saggezza"}, {"cha", "CAR", "Carisma"},
		{"", "DES", "Destrezza"}, {"", "Speciale", "Speciale"},
	} {
		got := catalogSpellResolution(map[string]any{
			"level": 1,
			"effects": map[string]any{
				"savingThrow": map[string]any{"dcType": map[string]any{"slug": tc.slug, "name": tc.name}, "dcSuccess": "half"},
				"damage":      []any{map[string]any{"damageAtSlotLevel": map[string]any{"1": "1d8"}}},
			},
		})
		if got == nil || got.Ability != tc.want {
			t.Errorf("save for %q should read %q, got %+v", tc.name, tc.want, got)
		}
	}
}

func TestDirectCatalogLinkRendersTheCompleteEntryInsideTheDashboard(t *testing.T) {
	stub := catalogDetailStub{detail: catalog.Detail{
		ResourceType: "subclasses", Slug: "life", Name: "Dominio della vita", Complete: true,
		Fields: map[string]any{"description": "Un dono divino."},
	}}
	mux := http.NewServeMux()
	mux.Handle("GET /catalog/{resource}/{edition}/{slug}", CatalogDetailByEditionHandler(map[string]CatalogDetailReader{"5e": stub}, "5.5e"))
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/catalog/subclasses/5e/life?class_slug=cleric", nil))
	body := response.Body.String()
	for _, want := range []string{`class="desk"`, `id="landing-search-query"`, `<dialog`, `id="desk-reader"`, "Chiudi dettaglio", "dashboard.js", "Dominio della vita", "Un dono divino.", "Copia JSON", "Copia Markdown"} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Contains(body, `class="site-nav"`) || strings.Count(body, `id="item-title"`) != 1 {
		t.Error("expected a single article in the dashboard layout")
	}
}

func TestClassFeatureAnchorsFollowLevelOrderWhenNamesRepeat(t *testing.T) {
	fields := map[string]any{"progression": map[string]any{
		"events": []any{
			map[string]any{"level": 12, "grants": []any{"increase-12"}},
			map[string]any{"level": 4, "grants": []any{"increase-4"}},
			map[string]any{"level": 8, "grants": []any{"increase-8"}},
		},
		"features": []any{
			map[string]any{"slug": "increase-12", "name": "Aumento"},
			map[string]any{"slug": "increase-4", "name": "Aumento"},
			map[string]any{"slug": "increase-8", "name": "Aumento"},
		},
	}}
	progression := catalogClassProgression(fields, "5e", "wizard")
	if len(progression.Features) != 3 {
		t.Fatalf("features=%v", progression.Features)
	}
	for i, slug := range []string{"increase-4", "increase-8", "increase-12"} {
		if progression.Features[i].Slug != slug {
			t.Fatalf("anchor #%d linked to %q, want %q", i+1, progression.Features[i].Slug, slug)
		}
	}
}

func TestClassSlotTableKeepsZerosAndUsesBaseClassLevels(t *testing.T) {
	stub := catalogDetailStub{detail: catalog.Detail{ResourceType: "classes", Slug: "warlock", Name: "Warlock", Complete: true, Fields: map[string]any{
		"progression": map[string]any{"events": []any{
			map[string]any{"level": 7, "proficiencyBonus": 3, "spellcasting": map[string]any{"cantripsKnown": 3, "spellsKnown": 8, "slots": []any{0, 0, 0, 2, 0}}},
			map[string]any{"level": 7, "subclassSlug": "fiend"},
		}},
	}}}
	mux := http.NewServeMux()
	mux.Handle("GET /catalog/{resource}/{edition}/{slug}", CatalogDetailByEditionHandler(map[string]CatalogDetailReader{"5e": stub}, "5.5e"))
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/catalog/classes/5e/warlock", nil))
	_, table, found := strings.Cut(response.Body.String(), `aria-label="Tabella della progressione per livello"`)
	if !found {
		t.Fatal("missing spell slot table in reader")
	}
	table, _, _ = strings.Cut(table, "</table>")
	for _, want := range []string{"Trucchetti", "Conosciuti", "Slot 5°", `<th scope="row">7°</th>`, "<td>3</td>", "<td>8</td>", "<td>–</td><td>–</td><td>–</td><td>2</td><td>–</td>"} {
		if !strings.Contains(table, want) {
			t.Errorf("missing %q in %s", want, table)
		}
	}
	if strings.Contains(table, "Slot 6°") || strings.Contains(table, "Preparati") || strings.Count(table, `scope="row"`) != 1 {
		t.Errorf("invented columns or duplicate levels: %s", table)
	}
}
