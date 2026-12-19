"""Exercise the homepage with Playwright. Set BASE_URL for a running catalog stack."""

import argparse
import os
from pathlib import Path
import socket
import subprocess
import sys
import tempfile
import time
import unittest
from urllib.parse import parse_qs, urlsplit
from urllib.request import urlopen

from playwright.sync_api import expect, sync_playwright


if __name__ == "__main__":
    options = argparse.ArgumentParser(add_help=False)
    options.add_argument("--base-url", default=os.environ.get("BASE_URL"))
    options.add_argument("--browser", choices=("chromium", "webkit", "firefox"))
    args, remaining = options.parse_known_args()
    if args.base_url:
        os.environ["BASE_URL"] = args.base_url
    if args.browser:
        os.environ["DASHBOARD_BROWSER"] = args.browser
    sys.argv[1:] = remaining


class Dashboard(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.base = os.getenv("BASE_URL", "").rstrip("/") or cls.local_site()
        browsers = Path(sys.prefix) / "browsers"
        if browsers.exists():
            os.environ.setdefault("PLAYWRIGHT_BROWSERS_PATH", str(browsers))
        driver = sync_playwright().start()
        cls.addClassCleanup(driver.stop)
        cls.browser = driver[os.getenv("DASHBOARD_BROWSER", "chromium")].launch()
        cls.addClassCleanup(cls.browser.close)

    @classmethod
    def local_site(cls):
        directory = tempfile.TemporaryDirectory()
        cls.addClassCleanup(directory.cleanup)
        binary = Path(directory.name) / "site"
        subprocess.run(["go", "build", "-o", binary, "./cmd/app"], check=True)
        with socket.socket() as sock:
            sock.bind(("127.0.0.1", 0))
            host, port = sock.getsockname()
        url = f"http://{host}:{port}"
        proc = subprocess.Popen(
            [binary], env={**os.environ, "HOST": host, "PORT": str(port)},
            stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
        )
        cls.addClassCleanup(proc.wait, timeout=20)
        cls.addClassCleanup(proc.terminate)
        for _ in range(150):
            if proc.poll() is not None:
                raise RuntimeError(f"Local server exited with {proc.returncode}")
            try:
                with urlopen(url + "/health", timeout=1):
                    return url
            except OSError:
                time.sleep(0.1)
        raise TimeoutError("Local server did not start")

    def setUp(self):
        self.page = self.browser.new_page(viewport={"width": 1366, "height": 768})
        self.addCleanup(self.page.close)
        self.page.set_default_timeout(3000)
        self.page.on("pageerror", lambda error: print("Page error:", error, file=sys.stderr))
        self.page.route("https://fonts.**", lambda route: route.abort())
        self.query = self.page.locator("#landing-search-query")

    def home(self, suffix=""):
        self.page.goto(self.base + "/" + suffix, wait_until="domcontentloaded")

    def test_H01_compact_workspace(self):
        self.home()
        expect(self.query).to_be_in_viewport()
        rail = self.page.get_by_role("complementary", name="Consultazione")
        self.assertLessEqual(rail.bounding_box()["width"], 1366 / 4)
        expect(self.page.get_by_text("Cerca una voce e fissala qui")).to_be_in_viewport()
        self.page.mouse.wheel(0, 1000)
        expect(self.query).to_be_in_viewport()

    def test_H02_search_replaces_the_index(self):
        self.home()
        expect(self.page.get_by_role("navigation", name="Tutto il compendio")).to_have_count(0)
        expect(self.page.locator("#landing-search-results")).to_be_empty()
        expect(self.page.get_by_role("radiogroup", name="Tema")).to_be_visible()

    def test_H03_native_form(self):
        page = self.browser.new_page(java_script_enabled=False)
        self.addCleanup(page.close)
        page.route("https://fonts.**", lambda route: route.abort())
        page.goto(self.base, wait_until="domcontentloaded")
        query = page.locator("#landing-search-query")
        query.fill("palla di fuoco")
        page.locator("#landing-search-edition").select_option("5e")
        with page.expect_request(self.base + "/cerca?q=palla+di+fuoco&edition=5e"):
            query.press("Enter")
        expect(page).to_have_url(self.base + "/?edition=5e&q=palla+di+fuoco")
        expect(query).to_have_value("palla di fuoco")
        expect(page.locator("#landing-search-edition")).to_have_value("5e")
        if os.getenv("BASE_URL"):
            page.locator('a[href="/catalog/spells/5e/fireball"]').click()
            expect(page.locator("#desk-reader h1")).to_have_text("Palla di fuoco")
            page.get_by_role("link", name="Chiudi dettaglio").click()
            expect(page).to_have_url(self.base + "/")

    def test_H04_theme_and_focus(self):
        self.home()
        self.page.get_by_role("radio", name="Scuro").press("Space")
        self.page.reload(wait_until="domcontentloaded")
        expect(self.page.get_by_role("radio", name="Scuro")).to_be_checked()
        expect(self.page.locator("html")).to_have_class("dark")
        self.query.focus()
        expect(self.page.get_by_role("search")).to_have_css("outline-style", "solid")

    def test_preference_cookies_work_across_tools_and_catalog(self):
        plain = self.page.goto(self.base + "/preparare", wait_until="domcontentloaded").body()
        banner = self.page.locator("#patreon-banner")
        expect(banner).to_be_visible()
        banner.get_by_role("button", name="Chiudi").click()
        expect(banner).to_be_hidden()
        self.page.get_by_role("radio", name="Scuro").press("Space")
        self.page.evaluate("localStorage.clear()")
        # The cacheable HTML stays identical for readers with preferences.
        self.assertEqual(self.page.request.get(self.base + "/preparare").body(), plain)
        self.home()
        expect(self.page.locator("html")).to_have_class("dark")
        self.page.goto(self.base + "/giocare", wait_until="domcontentloaded")
        expect(self.page.get_by_role("radio", name="Scuro")).to_be_checked()
        expect(banner).to_be_hidden()

    def catalog(self, *rows):
        requests = []

        def reply(route):
            requests.append(route.request.url.split("?", 1)[1])
            route.fulfill(json={"revision": "r1", "items": list(rows)})

        self.page.route("**/dashboard/names?*", reply)
        return requests

    def ready(self):
        expect(self.page.locator(".desk")).to_have_attribute("data-ready", "true")

    def test_H05_active_list(self):
        requests = self.catalog({"name": "Palla di fuoco", "kind": "Incantesimo",
                                 "href": "/catalog/spells/5.5e/fireball"})
        self.home()
        self.ready()
        self.assertEqual(requests, ["edition=5.5e"])
        self.query.fill("pa")
        expect(self.page.locator(".desk-result")).to_contain_text("Palla di fuoco")

    def test_H06_url_over_saved_edition(self):
        requests = self.catalog()
        self.home("?edition=5e")
        self.ready()
        self.home()
        self.ready()
        self.home("?edition=5.5e")
        self.ready()
        self.assertEqual(requests, ["edition=5e", "edition=5e", "edition=5.5e"])

    def test_H07_partial_fallback(self):
        held, lookups = [], []
        self.page.route("**/dashboard/names?*", lambda route: held.append(route))

        def partial(route):
            lookups.append(route.request.url)
            route.fulfill(json=[{"name": "Palla di fuoco", "kind": "Incantesimo",
                                 "href": "/catalog/spells/5e/fireball", "excerpt_match": "Palla"}])

        self.page.route("**/catalog-search?*", partial)
        self.home("?edition=5e")
        self.query.fill("pal")
        result = self.page.locator("#landing-search-results .desk-result")
        expect(result).to_have_attribute("href", "/catalog/spells/5e/fireball")
        expect(result).to_contain_text("Incantesimo · 2014")
        expect(result.locator("mark")).to_have_text("Palla")
        expect(self.page.get_by_role("button", name="Fissa Palla di fuoco")).to_be_visible()
        expect(self.page.get_by_text("Risultati parziali")).to_be_visible()
        self.assertEqual(lookups, [self.base + "/catalog-search?q=pal&edition=5e"])
        held[0].fulfill(json={"revision": "current", "items": []})
        self.ready()

    def test_H08_retry_preserves_query(self):
        calls = []

        def initial(route):
            calls.append(route.request.url)
            if len(calls) == 1:
                route.fulfill(status=503)
            else:
                route.fulfill(json={"revision": "next", "items": []})

        self.page.route("**/dashboard/names?*", initial)
        self.home()
        self.query.fill("pa")
        self.page.get_by_role("button", name="Riprova").click()
        self.ready()
        expect(self.query).to_have_value("pa")
        self.assertEqual(len(calls), 2)

    def lookup(self, *rows):
        self.catalog(*rows)
        self.home()
        self.ready()
        self.results = self.page.locator("#landing-search-results")

    def test_find_historical_title(self):
        path = "/catalog/magic-items/5.5e/armor"
        self.lookup({"name": "Armatura", "alias": "Armor", "legacyTitle": "Armatura +1, +2 o +3",
                     "kind": "Oggetto magico", "href": path})
        self.query.fill("Armatura +1, +2 o +3")
        expect(self.results.locator("a")).to_have_attribute("href", path)
        expect(self.results).not_to_contain_text("Nome inglese")

    @unittest.skipUnless(os.getenv("BASE_URL"), "requires both imported editions")
    def test_every_title_and_alias_reaches_its_own_result(self):
        for edition in ("5e", "5.5e"):
            with self.page.expect_response("**/dashboard/names?edition=" + edition) as response:
                self.home("?edition=" + edition)
            self.ready()
            items = response.value.json()["items"]
            self.assertTrue(items)
            # Exercise the actual input handler. Avoid a full-text request and
            # browser history write for each of the thousands of name searches.
            missing = self.query.evaluate("""(query, items) => {
                const results = document.querySelector('#landing-search-results');
                const missing = [];
                window.fetch = () => Promise.resolve(Response.json({items: []}));
                history.replaceState = () => {};
                for (const {name, alias, legacyTitle, href} of items) {
                    for (const title of new Set([name, alias, legacyTitle].filter(Boolean))) {
                        query.value = title;
                        query.dispatchEvent(new Event('input'));
                        const found = () => Array.from(results.querySelectorAll('a'))
                            .some(link => link.getAttribute('href') === href);
                        while (!found() && results.querySelector('.desk-more')) {
                            results.querySelector('.desk-more').click();
                        }
                        if (!found()) missing.push({title, href});
                    }
                }
                return missing;
            }""", items)
            self.assertEqual(missing, [], edition)

    def test_N01_prefixes_without_network(self):
        self.lookup({"name": "Palla di fuoco", "kind": "Incantesimo", "href": "/catalog/spells/5.5e/fireball"},
                    {"name": "Prono", "kind": "Condizione", "href": "/catalog/conditions/5.5e/prone"},
                    {"name": "Spada", "kind": "Arma", "href": "/catalog/equipment/5.5e/sword"})
        requests = []
        self.page.on("request", lambda request: requests.append(request.url))
        self.query.fill("p")
        expect(self.results.get_by_role("link")).to_have_count(2)
        self.query.fill("pa")
        expect(self.results.get_by_role("link")).to_have_count(1)
        expect(self.results.get_by_role("link")).to_contain_text("Palla di fuoco")
        self.assertEqual(requests, [])

    def test_N02_fragment(self):
        self.lookup({"name": "Palla di fuoco", "kind": "Incantesimo", "href": "/catalog/spells/5.5e/fireball"})
        self.query.fill("uo")
        expect(self.results.get_by_role("link")).to_have_count(0)
        self.query.fill("uoc")
        expect(self.results.get_by_role("link")).to_contain_text("Palla di fuoco")

    def test_N03_normalized_name(self):
        self.lookup({"name": "L’acqua dell’immortalità", "kind": "Regola", "href": "/catalog/rules/5.5e/acqua"})
        self.query.fill("   L'ACQUA   dell'immortalita ")
        expect(self.results.get_by_role("link")).to_contain_text("L’acqua dell’immortalità")

    def test_N04_english_name(self):
        self.lookup({"name": "Palla di fuoco", "alias": "Fireball", "kind": "Incantesimo",
                     "href": "/catalog/spells/5.5e/fireball"})
        for value in ("f", "fireball"):
            self.query.fill(value)
            link = self.results.get_by_role("link")
            expect(link).to_contain_text("Palla di fuoco")
            expect(link).to_contain_text("Nome inglese")
            expect(link).to_have_attribute("href", "/catalog/spells/5.5e/fireball")

    def test_N05_ordered_words(self):
        self.lookup({"name": "Palla di fuoco", "kind": "Incantesimo", "href": "/catalog/spells/5.5e/fireball"})
        self.query.fill("palla fuoco")
        expect(self.results.get_by_role("link")).to_contain_text("Palla di fuoco")
        self.query.fill("fuoco palla")
        expect(self.results.get_by_role("link")).to_have_count(0)

    def test_N06_one_edit(self):
        self.lookup({"name": "Palla di fuoco", "kind": "Incantesimo", "href": "/catalog/spells/5.5e/fireball"})
        for value in ("pala fuoco", "pallla fuoco", "palla fuocoX", "palla fioco"):
            self.query.fill(value)
            expect(self.results.get_by_role("link")).to_contain_text("Nome simile")
        for value in ("pala foco", "pallla fioco", "palla du fuoco", "pal fioco"):
            self.query.fill(value)
            expect(self.results.get_by_role("link")).to_have_count(0)

    def test_N07_deterministic_ranking(self):
        rows = [("Palla di fuoco", ""), ("La pala", ""), ("Pala di ferro", ""),
                ("Pala", ""), ("Vanga", "Pala"), ("Rana", "Palace")]
        self.lookup(*({"name": name, "alias": alias, "kind": "Voce", "href": f"/catalog/rules/5e/{i}"}
                      for i, (name, alias) in enumerate(rows)))
        self.query.fill("pala")
        expect(self.results.locator("a strong")).to_have_text([
            "Pala", "Vanga", "Pala di ferro", "Rana", "La pala", "Palla di fuoco",
        ])

    def test_N08_spell_at_a_glance(self):
        facts = "3° livello · 45 metri · azione"
        self.lookup({"name": "Palla di fuoco", "kind": "Incantesimo", "facts": facts,
                     "href": "/catalog/spells/5.5e/fireball"},
                    {"name": "Palla di fuoco ritardata", "kind": "Incantesimo",
                     "href": "/catalog/spells/5.5e/delayed-blast-fireball"})
        self.query.fill("palla di fu")
        expect(self.results.get_by_role("link")).to_have_count(2)
        line = self.results.get_by_text(facts)
        expect(line).to_be_in_viewport()
        self.assertLess(line.bounding_box()["height"], 28)

    def test_N09_monster_from_local_facts(self):
        self.lookup({"name": "Goblin guerriero", "kind": "Mostro", "facts": "CA 15 · PF 10 · GS 1/4",
                     "href": "/catalog/monsters/5.5e/goblin-warrior"})
        reads = []
        self.page.on("request", lambda r: reads.append(r.url) if "/entry?" in r.url or "/catalog/" in r.url else None)
        self.query.fill("goblin")
        expect(self.results.get_by_role("link")).to_contain_text("CA 15 · PF 10 · GS 1/4")
        self.assertEqual(reads, [])

    def test_N10_same_slug_different_kinds(self):
        kinds = {"spells": "Incantesimo", "equipment": "Equipaggiamento", "magic-items": "Oggetto magico"}
        self.lookup(*({"name": "Scudo", "kind": kind, "href": f"/catalog/{key}/5.5e/shield"}
                      for key, kind in kinds.items()))
        self.query.fill("scudo")
        for key, kind in kinds.items():
            row = self.results.locator(f'a[href="/catalog/{key}/5.5e/shield"]')
            expect(row).to_contain_text(kind + " · 2024")

    def test_N11_reach_names_beyond_twenty(self):
        self.lookup(*({"name": f"Prova {i:03}", "kind": "Regola", "href": f"/catalog/rules/5.5e/{i}"}
                      for i in range(120)))
        self.query.fill("p")
        expect(self.results.get_by_role("link")).to_have_count(20)
        self.results.get_by_role("button", name="Altri risultati").click()
        expect(self.results.get_by_role("link")).to_have_count(40)
        expect(self.results.get_by_role("link", name="Prova 020")).to_be_focused()

    def test_N12_switch_preserves_query(self):
        old = []

        def page_for_edition(route):
            if route.request.url.endswith("5.5e"):
                old.append(route)
                return
            route.fulfill(json={"revision": "new", "items": [
                {"name": "Palla di fuoco", "kind": "Incantesimo", "href": "/catalog/spells/5e/fireball"}
            ]})

        self.page.route("**/dashboard/names?*", page_for_edition)
        self.page.route("**/catalog-search?*", lambda route: route.fulfill(json=[]))
        self.home()
        self.query.fill("palla")
        self.page.locator("#landing-search-edition").select_option("5e")
        self.ready()
        self.assertEqual(len(old), 1)
        old[0].fulfill(json={"revision": "old", "items": []})
        expect(self.query).to_have_value("palla")
        expect(self.page.locator("#landing-search-results a")).to_have_attribute("href", "/catalog/spells/5e/fireball")

    def test_N13_late_fallback(self):
        names, partial = [], []
        self.page.route("**/dashboard/names?*", lambda route: names.append(route))
        self.page.route("**/catalog-search?*", lambda route: partial.append(route))
        self.home()
        with self.page.expect_request("**/catalog-search?*"):
            self.query.fill("palla")
        expect(self.page.get_by_text("Risultati parziali")).to_be_visible()
        names[0].fulfill(json={"revision": "r1", "items": [
            {"name": "Palla di fuoco", "kind": "Incantesimo", "href": "/catalog/spells/5.5e/fireball"}
        ]})
        self.ready()
        partial[0].fulfill(json=[{"name": "Stale", "resource_type": "spells", "slug": "stale"}])
        expect(self.page.locator("#landing-search-results a")).to_contain_text("Palla di fuoco")
        expect(self.page.get_by_text("Risultati parziali")).to_be_hidden()

    def test_N14_whitespace_clears_the_results(self):
        self.lookup({"name": "Prono", "kind": "Condizione", "href": "/catalog/conditions/5.5e/prone"})
        self.query.fill("p")
        expect(self.results.get_by_role("link")).to_have_count(1)
        self.query.fill("    ")
        expect(self.page.get_by_role("radiogroup", name="Tema")).to_be_visible()
        expect(self.results.get_by_role("link")).to_have_count(0)

    def test_T01_names_do_not_wait_for_passages(self):
        requests = []
        self.page.route("**/dashboard/passages?*", lambda route: requests.append(route))
        self.lookup({"name": "Fuga", "kind": "Regola", "href": "/catalog/rules/5.5e/fuga"},
                    {"name": "Goblin guerriero", "kind": "Mostro", "href": "/catalog/monsters/5.5e/goblin-warrior"})
        self.query.fill("fug")
        expect(self.results.get_by_text("Cerco anche nel testo…")).to_be_visible()
        expect(self.results.get_by_role("link")).to_contain_text("Fuga")
        self.page.wait_for_timeout(2000)
        expect(self.results.get_by_role("link")).to_have_count(1)
        self.assertEqual(len(requests), 1)
        requests[0].fulfill(json={"items": [{"href": "/catalog/monsters/5.5e/goblin-warrior",
                                              "heading": "Azioni bonus", "at": "bonus", "match": "Fug", "after": "a agile"}]})
        expect(self.results.locator("a strong")).to_have_text(["Fuga", "Goblin guerriero"])
        expect(self.results.get_by_text("Cerco anche nel testo…")).to_be_hidden()

    def test_T02_mark_source_as_text(self):
        self.page.route("**/dashboard/passages?*", lambda route: route.fulfill(json={"items": [
            {"href": "/catalog/rules/5.5e/glossary-concentration", "heading": "Concentrazione", "at": "p1",
             "before": "<img> ", "match": "metà", "after": " dei danni subiti"},
        ]}))
        self.lookup({"name": "Concentrazione", "kind": "Glossario", "href": "/catalog/rules/5.5e/glossary-concentration"})
        self.query.fill("meta")
        expect(self.results.locator("mark")).to_have_text("metà")
        expect(self.results.get_by_role("link")).to_contain_text("<img> metà dei danni subiti")
        expect(self.results.locator("img")).to_have_count(0)

    def test_T03_preserve_matching_row(self):
        held = []
        self.page.route("**/dashboard/passages?*", lambda route: held.append(route))
        self.lookup({"name": "Prono", "kind": "Condizione", "href": "/catalog/conditions/5.5e/prone"})
        self.query.fill("prono")
        link = self.results.get_by_role("link")
        expect(link).to_be_visible()
        link.focus()
        original = link.element_handle()
        held[0].fulfill(json={"items": [{"href": "/catalog/conditions/5.5e/prone", "at": "p", "match": "prono"}]})
        expect(self.results.locator("mark")).to_have_text("prono")
        expect(link).to_have_count(1)
        self.assertTrue(original.evaluate("a => a === document.activeElement"))

    def test_T04_only_current_passage_can_finish(self):
        requests = []
        self.page.route("**/dashboard/passages?*", lambda route: requests.append(route))
        self.lookup({"name": "Goblin", "kind": "Mostro", "href": "/catalog/monsters/5.5e/goblin"})
        for value in ("fuga", "prono", "fuga"):
            with self.page.expect_request("**/dashboard/passages?*"):
                self.query.fill(value)
        expect(self.results.get_by_text("Cerco anche nel testo…")).to_be_visible()
        current = {"href": "/catalog/monsters/5.5e/goblin", "match": "Fuga", "at": "p"}
        requests[2].fulfill(json={"items": [current]})
        expect(self.results.locator("mark")).to_have_text("Fuga")
        requests[1].fulfill(status=503)
        requests[0].fulfill(json={"items": [{**current, "match": "Vecchia"}]})
        expect(self.results.locator("mark")).to_have_text("Fuga")
        with self.page.expect_request("**/dashboard/passages?*"):
            self.query.fill("prono")
        self.query.fill("")
        requests[3].fulfill(status=503)
        expect(self.results).to_be_empty()

    def test_T05_empty_only_after_server_response(self):
        requests = []
        self.page.route("**/dashboard/passages?*", lambda route: requests.append(route))
        self.lookup()
        self.query.fill("zzzzz")
        expect(self.results.get_by_text("Cerco anche nel testo…")).to_be_visible()
        expect(self.results.get_by_text("Nessun risultato")).to_have_count(0)
        requests[0].fulfill(json={"items": []})
        expect(self.results.get_by_text("Nessun risultato")).to_be_visible()

    def test_T06_retry_text_without_losing_names(self):
        calls = []

        def text(route):
            calls.append(route.request.url)
            if len(calls) % 2:
                route.fulfill(status=503)
            else:
                route.fulfill(json={"items": [{"href": "/catalog/conditions/5.5e/prone", "at": "p", "match": "Prova"}]})

        self.page.route("**/dashboard/passages?*", text)
        self.lookup({"name": "Prono", "kind": "Condizione", "href": "/catalog/conditions/5.5e/prone"})
        for term, expected in (("prono", 1), ("prova", 0)):
            self.query.fill(term)
            expect(self.results.get_by_text("Ricerca nel testo non disponibile")).to_be_visible()
            expect(self.results.get_by_role("link")).to_have_count(expected)
            self.results.get_by_role("button", name="Riprova").click()
            expect(self.results.locator("mark")).to_have_text("Prova")
            self.assertEqual(calls[-1], calls[-2])

    def test_T07_more_passages_after_merged_row(self):
        def text(route):
            if "after=second" in route.request.url:
                route.fulfill(json={"items": [{"href": "/catalog/rules/5.5e/20", "match": "via", "at": "p"}]})
            else:
                route.fulfill(json={"items": [{"href": f"/catalog/rules/5.5e/{i}", "match": "via", "at": "p"}
                                              for i in range(20)], "next": "second"})

        self.page.route("**/dashboard/passages?*", text)
        self.lookup(*({"name": f"Voce {i}" if i else "Via", "kind": "Regola", "href": f"/catalog/rules/5.5e/{i}"}
                      for i in range(21)))
        self.query.fill("via")
        expect(self.results.get_by_role("link")).to_have_count(20)
        self.results.get_by_role("button", name="Altri passaggi").click()
        expect(self.results.get_by_role("link")).to_have_count(21)
        expect(self.results.get_by_text("Voce 20", exact=True)).to_be_visible()
        expect(self.results.get_by_role("button", name="Altri passaggi")).to_have_count(0)

    def test_T08_announce_without_moving_focus(self):
        held = []
        self.page.route("**/dashboard/passages?*", lambda route: held.append(route))
        self.lookup({"name": "Prono", "kind": "Condizione", "href": "/catalog/conditions/5.5e/prone"})
        self.query.fill("prono")
        status = self.results.get_by_role("status")
        expect(status).to_contain_text("Cerco anche nel testo…")
        held[0].fulfill(json={"items": []})
        expect(status).to_have_text("1 risultato")
        expect(self.query).to_be_focused()

    def test_I01_focus_search_with_slash(self):
        self.lookup()
        self.query.fill("prono")
        drawer = self.drawer().locator("summary")
        drawer.focus()
        expect(drawer).to_be_focused()
        self.page.keyboard.press("/")
        expect(self.query).to_be_focused()
        self.page.keyboard.type("danno/")
        expect(self.query).to_have_value("danno/")

    def test_I02_enter_opens_first_result(self):
        path = "/catalog/spells/5.5e/fireball"
        self.page.route("**/dashboard/entry?*", lambda r: r.fulfill(
            content_type="text/html", body='<article class="item-content"><h1>Palla di fuoco</h1><p>8d6</p></article>'))
        self.lookup({"name": "Palla di fuoco", "kind": "Incantesimo", "alias": "Fireball", "href": path})
        self.query.fill("fireball")
        home = self.page.url
        self.query.press("Enter")
        expect(self.page).to_have_url(self.base + path)
        dialog = self.page.get_by_role("dialog")
        expect(dialog).to_contain_text("8d6")
        self.assertTrue(dialog.evaluate("el => el.matches(':modal')"))
        self.assertLessEqual(dialog.bounding_box()["width"], 900)
        self.assertAlmostEqual(dialog.bounding_box()["x"] * 2 + dialog.bounding_box()["width"], 1366)
        self.page.keyboard.press("Escape")
        expect(dialog).to_have_count(0)
        expect(self.page).to_have_url(home)
        expect(self.query).to_be_focused()
        expect(self.query).to_have_value("fireball")

    def test_catalog_headings_stand_out_from_the_ruling(self):
        self.page.route("**/dashboard/entry?*", lambda r: r.fulfill(
            content_type="text/html", body="""
            <article class="item-content" data-catalog-resource="rules">
                <p class="catalog-edition">Regola · 2024</p>
                <h1 class="item-title">Movimento e posizione</h1>
                <div class="item-description"><h2>Terreno difficile</h2><p>Muoversi costa di più.</p></div>
            </article>"""))
        self.lookup({"name": "Movimento e posizione", "kind": "Regola", "href": "/catalog/rules/5.5e/movement"})
        self.query.fill("movimento")
        self.query.press("Enter")
        reader = self.page.locator(".desk-reader-body")
        expect(reader.locator("h2")).to_be_visible()
        for width in (390, 768, 1440):
            with self.subTest(width=width):
                self.page.set_viewport_size({"width": width, "height": 844})
                title, heading, prose = reader.locator("h1, h2, .item-description p").evaluate_all("""els =>
                    els.map(el => {
                        const style = getComputedStyle(el);
                        return [style.fontFamily, parseFloat(style.fontSize), style.color];
                    })""")
                self.assertEqual(title[0], heading[0])
                self.assertNotEqual(prose[0], heading[0])
                self.assertNotEqual(prose[2], heading[2])
                self.assertGreater(title[1], heading[1])
                self.assertGreater(heading[1], prose[1])
                self.assertTrue(reader.evaluate("el => el.scrollWidth <= el.clientWidth"))

    @unittest.skipUnless(os.getenv("BASE_URL"), "requires both imported editions")
    def test_short_definitions_fit_the_content_without_extra_tabs(self):
        self.page.set_viewport_size({"width": 1440, "height": 900})
        reader = self.page.get_by_role("dialog")
        for path in ("/catalog/damage-types/5.5e/fire", "/catalog/alignments/5e/lawful-good",
                     "/catalog/skills/5.5e/acrobatics"):
            self.page.goto(self.base + path, wait_until="domcontentloaded")
            expect(reader.locator(".item-description")).to_be_visible()
            expect(reader.get_by_role("tablist")).to_have_count(0)
            body = reader.locator(".desk-reader-body").bounding_box()
            article = reader.locator("article").bounding_box()
            self.assertLessEqual(abs(body["height"] - article["height"]), 2, path)
            self.assertLess(reader.bounding_box()["height"], 630, path)
            expect(reader.get_by_role("button", name="Copia Markdown")).to_be_in_viewport()

    @unittest.skipUnless(os.getenv("BASE_URL"), "requires both imported editions")
    def test_catalog_tabs_keep_combat_facts_in_reach(self):
        path = self.base + "/catalog/monsters/5.5e/goblin-warrior"
        self.page.set_viewport_size({"width": 390, "height": 844})
        self.page.goto(path, wait_until="domcontentloaded")
        reader = self.page.get_by_role("dialog")
        actions = reader.get_by_role("tab", name="Azioni", exact=True)
        stats = reader.get_by_role("tab", name="Statistiche", exact=True)
        expect(actions).to_have_attribute("aria-selected", "true")
        expect(stats).to_have_attribute("tabindex", "-1")
        expect(reader.get_by_role("tabpanel")).to_have_count(1)
        expect(reader.get_by_role("tabpanel")).to_contain_text("Fuga agile")
        actions.press("ArrowRight")
        expect(stats).to_be_focused()
        expect(stats).to_have_attribute("aria-selected", "true")
        expect(reader.get_by_role("tabpanel", name="Statistiche")).to_contain_text("Scurovisione")
        expect(reader.get_by_text("Fuga agile", exact=True)).to_be_hidden()
        expect(reader.get_by_text("CA", exact=True)).to_be_in_viewport()
        stats.press("Home")
        expect(actions).to_be_focused()
        actions.press("End")
        expect(stats).to_be_focused()
        stats.press("ArrowRight")
        expect(actions).to_be_focused()
        actions.press("ArrowLeft")
        expect(stats).to_be_focused()
        actions.click()
        expect(reader.get_by_role("tabpanel", name="Azioni")).to_be_visible()
        self.page.goto(self.base + "/catalog/conditions/5.5e/prone", wait_until="domcontentloaded")
        expect(reader.get_by_role("tablist")).to_have_count(0)

        plain = self.browser.new_page(java_script_enabled=False)
        self.addCleanup(plain.close)
        plain.route("https://fonts.**", lambda route: route.abort())
        plain.goto(path, wait_until="domcontentloaded")
        expect(plain.get_by_role("tablist")).to_have_count(0)
        for text in ("Fuga agile", "Scurovisione"):
            expect(plain.locator("article").get_by_text(text, exact=True)).to_be_visible()

    @unittest.skipUnless(os.getenv("BASE_URL"), "requires both imported editions")
    def test_monster_rule_keeps_rolls_and_spell_links_in_reach(self):
        self.page.set_viewport_size({"width": 390, "height": 844})
        reader = self.page.get_by_role("dialog")
        for edition, spells in (("5e", 16), ("5.5e", 9)):
            self.page.goto(self.base + f"/catalog/monsters/{edition}/adult-white-dragon", wait_until="domcontentloaded")
            breath = reader.locator(".catalog-turn-details > ul > li").filter(has_text="Soffio di freddo").first
            expect(breath).to_contain_text("Ricarica 5–6 su 1d6")
            expect(breath.locator("dl")).to_have_count(0)
            roll = breath.get_by_text("54 (12d8)", exact=True)
            expect(roll).to_be_visible()
            self.assertEqual(roll.evaluate("el => el.getClientRects().length"), 1)
            expect(breath.get_by_role("link", name="freddo", exact=True)).to_have_attribute(
                "href", f"/catalog/damage-types/{edition}/cold")

            self.page.goto(self.base + f"/catalog/monsters/{edition}/mage", wait_until="domcontentloaded")
            if edition == "5e":
                reader.get_by_role("tab", name="Capacità", exact=True).click()
            listing = reader.locator(".catalog-action-spells").first
            expect(listing).to_be_visible()
            expect(listing.locator(f'a[href^="/catalog/spells/{edition}/"]')).to_have_count(spells)
            self.assertTrue(listing.evaluate("el => el.scrollWidth <= el.clientWidth"))
            fireball = listing.get_by_role("link", name="palla di fuoco", exact=True)
            fireball.click()
            expect(reader.locator("article")).to_have_attribute("data-catalog-slug", "fireball")
            expect(reader.locator("article")).to_have_attribute("data-catalog-edition", edition)
            self.page.go_back()
            expect(listing).to_be_visible()

    def test_reader_restores_result_and_keeps_background_inert(self):
        path = "/catalog/conditions/5e/prone"
        self.page.route("**/dashboard/entry?*", lambda r: r.fulfill(
            content_type="text/html", body='<article class="item-content"><h1>Prono</h1><p>A terra.</p></article>'))
        self.catalog({"name": "Prono", "kind": "Condizione", "href": path})
        self.home("?edition=5e&q=pr")
        self.ready()
        link = self.page.locator(".desk-result")
        link.click()
        dialog = self.page.get_by_role("dialog")
        expect(dialog).to_contain_text("A terra.")
        self.query.evaluate("el => el.focus()")
        expect(self.query).not_to_be_focused()
        self.page.mouse.click(10, 10)
        expect(dialog).to_have_count(0)
        expect(link).to_be_focused()
        expect(self.page.locator(".desk-preview")).to_have_count(0)
        link.press("Enter")
        expect(dialog).to_be_visible()
        dialog.get_by_label("Chiudi dettaglio").click()
        expect(link).to_be_focused()
        expect(self.page.locator("#landing-search-edition")).to_have_value("5e")

    def test_pin_canonical_subclass_reference_from_a_shared_link(self):
        path = "/catalog/subclasses/5e/life?class_slug=cleric"
        self.catalog({"name": "Dominio della vita", "kind": "Sottoclasse", "href": path})
        self.page.route("**/dashboard/entry?*", lambda r: r.fulfill(
            content_type="text/html", body="<article><h1>Dominio della vita</h1></article>"))
        self.home("?edition=5e")
        self.ready()
        self.query.fill("vita")
        link = self.page.locator(".desk-result")
        link.evaluate("node => node.href += '&via=encounter'")
        link.click()
        reader = self.page.get_by_role("dialog")
        reader.get_by_role("button", name="Fissa", exact=True).click()
        self.page.keyboard.press("Escape")
        expect(self.page.locator(".desk-card h2 a")).to_have_attribute("href", path)
        self.assertEqual(self.page.evaluate("JSON.parse(localStorage['desk.workspace']).row[0].href"), path)

    @unittest.skipUnless(os.getenv("BASE_URL"), "requires both imported editions")
    def test_old_bookmark_keeps_a_canonical_pin_on_reload(self):
        self.page.goto(self.base + "/srd/glossario/5.5e/concentrazione?via=encounter", wait_until="domcontentloaded")
        reader = self.page.get_by_role("dialog")
        expect(reader.locator("h1")).to_have_text("Concentrazione")
        reader.get_by_role("button", name="Fissa", exact=True).click()
        self.page.keyboard.press("Escape")
        link = self.page.locator(".desk-card h2 a")
        expect(link).to_have_attribute("href", "/catalog/rules/5.5e/glossary-concentration")
        self.page.reload(wait_until="domcontentloaded")
        link.click()
        expect(reader.locator("h1")).to_have_text("Concentrazione")

    def test_reader_restores_tabs_for_references_and_pinned_passages(self):
        path = "/catalog/monsters/5.5e/dragon"
        related = "/catalog/rules/5.5e/flying"

        def entry(route):
            article = f"""
                <article class="item-content" data-catalog-resource="monsters">
                    <h1>Drago</h1>
                    <div id="actions" data-catalog-panel="Azioni">
                        <a href="{related}">Volo</a><p style="height:1500px">Morso</p>
                    </div>
                    <div id="traits" data-catalog-panel="Capacità">
                        <p style="height:1200px">Tratti</p>
                        <p data-passage><mark>Ali</mark></p>
                    </div>
                </article>"""
            if "flying" in route.request.url:
                article = "<article><h1>Volo</h1></article>"
            route.fulfill(content_type="text/html", body=article)

        self.page.route("**/dashboard/entry?*", entry)
        self.page.route("**/dashboard/passages?*", lambda r: r.fulfill(json={
            "items": [{"href": path, "match": "Ali", "at": "p1"}]}))
        self.lookup({"name": "Drago", "kind": "Mostro", "href": path})
        self.query.fill("ali")
        expect(self.results.locator("mark")).to_have_text("Ali")
        self.query.press("Shift+Enter")
        link = self.page.locator(".desk-card h2 a")
        link.click()
        body = self.page.locator(".desk-reader-body")
        expect(body.get_by_role("tabpanel", name="Capacità")).to_be_visible()
        expect(body.locator("mark")).to_be_in_viewport()
        body.get_by_role("tab", name="Azioni").click()
        body.get_by_role("link", name="Volo").click()
        expect(body.locator("h1")).to_have_text("Volo")
        self.page.go_back()
        actions = body.get_by_role("tabpanel", name="Azioni")
        expect(actions).to_be_visible()
        body.evaluate("el => el.scrollTop = 320")
        self.page.keyboard.press("Escape")
        expect(link).to_be_focused()
        link.click()
        expect(actions).to_be_visible()
        self.assertEqual(body.evaluate("el => el.scrollTop"), 320)

    def test_reader_history_keeps_subclass_and_both_scroll_positions(self):
        first = "/catalog/subclasses/5e/life?class_slug=cleric"
        second = "/catalog/classes/5e/cleric"

        def entry(route):
            link = f'<a href="{second}">Chierico</a>'
            if "subclasses" in route.request.url:
                self.assertIn("class_slug%3Dcleric", route.request.url)
                article = self.entry_html(link)
            else:
                article = self.entry_html("Chierico")
            route.fulfill(content_type="text/html", body=article)

        self.page.route("**/dashboard/entry?*", entry)
        self.catalog({"name": "Dominio della vita", "kind": "Sottoclasse", "href": first})
        self.home("?edition=5e&q=do")
        self.ready()
        self.page.locator(".desk-result").click()
        dialog = self.page.get_by_role("dialog")
        reading = dialog.locator(".desk-reader-body")
        expect(dialog.get_by_text("Chierico", exact=True)).to_be_in_viewport()
        top = reading.evaluate("el => el.scrollTop")
        reading.get_by_role("link", name="Chierico").click()
        expect(self.page).to_have_url(self.base + second)
        expect(dialog.locator("[data-passage]")).to_have_text("Chierico")
        reading.evaluate("el => el.scrollTop = 432")
        self.page.go_back()
        expect(self.page).to_have_url(self.base + first)
        expect(reading.get_by_role("link", name="Chierico")).to_be_visible()
        self.assertAlmostEqual(reading.evaluate("el => el.scrollTop"), top, delta=1)
        self.page.go_forward()
        expect(self.page).to_have_url(self.base + second)
        expect(dialog.locator("[data-passage]")).to_have_text("Chierico")
        self.assertEqual(reading.evaluate("el => el.scrollTop"), 432)
        self.page.keyboard.press("Escape")
        expect(self.page).to_have_url(self.base + first)
        expect(reading.get_by_role("link", name="Chierico")).to_be_visible()
        self.assertAlmostEqual(reading.evaluate("el => el.scrollTop"), top, delta=1)
        self.page.keyboard.press("Escape")
        expect(self.page).to_have_url(self.base + "/?edition=5e&q=do")
        expect(self.query).to_have_value("do")
        expect(self.page.locator(".desk-result")).to_be_focused()

    def open_mage_bookmark(self, name="Mago"):
        mage = "/catalog/monsters/5.5e/mage"
        spell = "/catalog/spells/5.5e/fireball"
        condition = "/catalog/conditions/5.5e/burning"
        self.catalog({"name": name, "href": mage, "kind": "Mostro"},
                     {"name": "Palla di fuoco", "href": spell, "kind": "Incantesimo"},
                     {"name": "Incendiato", "href": condition, "kind": "Condizione"})
        articles = {
            mage: f'<h1>{name}</h1><a href="{spell}">Palla di fuoco</a>',
            spell: f"""<h1>Palla di fuoco</h1>
                <div id="description" data-catalog-panel="Descrizione"><a href="#effect">Effetto</a></div>
                <div id="effects" data-catalog-panel="Effetti">
                    <p style="height:1200px">Fiamme</p>
                    <a id="effect" href="{condition}">Incendiato</a>
                </div>""",
            condition: "<h1>Incendiato</h1>",
        }
        # Serve the same article on a direct visit, a reload and a fragment request.
        home = self.page.request.get(self.base + "/").text()

        def entry(route):
            url = urlsplit(route.request.url)
            path = url.path if route.request.is_navigation_request() else parse_qs(url.query)["ref"][0]
            html = f'<article data-catalog-edition="5.5e">{articles[path]}</article>'
            if route.request.is_navigation_request():
                html = home.replace("</div></dialog>", html + "</div></dialog>", 1)
            route.fulfill(content_type="text/html", body=html)

        self.page.route("**/dashboard/entry?*", entry)
        self.page.route(self.base + "/catalog/**", entry)
        self.page.goto(self.base + mage, wait_until="domcontentloaded")
        self.ready()
        reader = self.page.get_by_role("dialog")
        expect(reader.locator("h1")).to_have_text(name)
        return reader

    def test_close_retraces_links_from_a_bookmark_one_at_a_time(self):
        reader = self.open_mage_bookmark()
        reader.get_by_role("link", name="Palla di fuoco").click()
        reader.get_by_role("link", name="Effetto").click()
        body = reader.locator(".desk-reader-body")
        top = body.evaluate("el => el.scrollTop")
        self.assertGreater(top, 0)
        reader.get_by_role("link", name="Incendiato").click()
        expect(reader.locator("h1")).to_have_text("Incendiato")
        self.page.mouse.click(10, 10)
        expect(self.page).to_have_url(self.base + "/catalog/spells/5.5e/fireball#effect")
        expect(reader.get_by_role("tabpanel", name="Effetti")).to_be_visible()
        expect(body).to_have_js_property("scrollTop", top)
        expect(body).to_be_focused()
        self.page.keyboard.press("Escape")
        expect(reader.locator("h1")).to_have_text("Mago")
        self.page.keyboard.press("Escape")
        expect(reader).not_to_be_visible()
        expect(self.page).to_have_url(self.base + "/?edition=5.5e")
        expect(self.query).to_be_focused()

    def test_forward_after_closing_a_bookmark_reopens_the_link_as_the_first_detail(self):
        reader = self.open_mage_bookmark()
        reader.get_by_role("link", name="Palla di fuoco").click()
        reader.get_by_role("button", name="Torna a Mago").click()
        expect(reader.locator("h1")).to_have_text("Mago")
        reader.get_by_label("Chiudi dettaglio").click()
        expect(reader).to_be_hidden()
        self.page.go_forward()
        expect(reader.locator("h1")).to_have_text("Palla di fuoco")
        expect(reader.get_by_label("Chiudi dettaglio")).to_be_visible()
        self.page.reload(wait_until="domcontentloaded")
        reader.get_by_role("button", name="Fissa", exact=True).click()
        expect(reader.get_by_role("button", name="Fissata")).to_be_disabled()
        self.page.keyboard.press("Escape")
        expect(reader).to_be_hidden()
        expect(self.page).to_have_url(self.base + "/?edition=5.5e")

    def test_reader_back_names_the_previous_detail_even_on_a_phone(self):
        name = "Mago del consiglio delle sette torri di cristallo"
        reader = self.open_mage_bookmark(name)
        close = reader.get_by_label("Chiudi dettaglio")
        expect(close).to_be_visible()
        reader.get_by_role("link", name="Palla di fuoco").click()
        back = reader.get_by_role("button", name="Torna a " + name)
        expect(back).to_contain_text(name)
        expect(close).to_be_hidden()
        reader.get_by_role("tab", name="Effetti").click()
        reader.get_by_role("link", name="Incendiato").click()
        expect(reader.locator("h1")).to_have_text("Incendiato")
        self.page.reload(wait_until="domcontentloaded")
        reader.get_by_role("button", name="Torna a Palla di fuoco").click()
        expect(reader.get_by_role("tabpanel", name="Effetti")).to_be_visible()
        self.page.set_viewport_size({"width": 390, "height": 844})
        title = back.get_by_text(name, exact=True)
        expect(title).to_be_visible()
        expect(title).to_have_css("text-overflow", "ellipsis")
        self.assertTrue(title.evaluate("el => el.scrollWidth > el.clientWidth"))
        self.page.set_viewport_size({"width": 320, "height": 568})
        expect(title).to_be_hidden()
        expect(back).to_be_in_viewport(ratio=1)
        expect(reader.get_by_role("button", name="Fissa", exact=True)).to_be_in_viewport(ratio=1)
        back.click()
        expect(reader.locator("h1")).to_have_text(name)
        expect(close).to_be_visible()

    def test_pin_returns_one_detail_at_a_time_and_keeps_the_first_open(self):
        reader = self.open_mage_bookmark()
        pin = reader.get_by_role("button", name="Fissa", exact=True)
        pinned = reader.get_by_role("button", name="Fissata", exact=True)
        reader.get_by_role("link", name="Palla di fuoco").click()
        reader.get_by_role("link", name="Effetto").click()
        reader.get_by_role("link", name="Incendiato").click()
        pin.click()
        expect(reader.get_by_role("link", name="Incendiato")).to_be_in_viewport()
        self.page.go_forward()
        expect(reader.locator("h1")).to_have_text("Incendiato")
        expect(pinned).to_be_disabled()
        self.page.go_back()
        pin.click()
        expect(reader.locator("h1")).to_have_text("Mago")
        pin.click()
        expect(pinned).to_be_disabled()
        expect(reader.locator("h1")).to_have_text("Mago")
        reader.get_by_label("Chiudi dettaglio").click()
        expect(self.page.locator(".desk-card h2")).to_have_text(["Incendiato", "Palla di fuoco", "Mago"])

    def test_pinning_a_linked_detail_keeps_the_source_card_in_view(self):
        self.page.set_viewport_size({"width": 390, "height": 844})
        prone = '<article><h1>Prono</h1><a href="/catalog/rules/5.5e/attack">Attacco</a></article>'
        self.page.route("**/dashboard/entry?*", lambda r: r.fulfill(
            content_type="text/html", body=prone if "prono" in r.request.url else '<article><h1>Attacco</h1></article>'))
        self.page.route("**/dashboard/preview?*", lambda r: r.fulfill(json={"kind": "Glossario"}))
        card, = self.pin_names("Prono")
        title = card.locator("h2 a")
        title.click()
        reader = self.page.get_by_role("dialog")
        reader.get_by_role("link", name="Attacco").click()
        reader.get_by_role("button", name="Fissa", exact=True).click()
        expect(reader.locator("h1")).to_have_text("Prono")
        self.page.keyboard.press("Escape")
        expect(title).to_be_focused()
        expect(title).to_be_in_viewport()
        expect(self.page.locator(".desk-switch")).to_contain_text("1 / 2")

    def test_reader_drawer_returns_to_the_parent_and_keeps_the_first_detail_open(self):
        self.page.set_viewport_size({"width": 320, "height": 568})
        reader = self.open_mage_bookmark()
        stash = reader.get_by_role("button", name="Metti da parte")
        stored = reader.get_by_role("button", name="Nel cassetto")
        reader.get_by_role("link", name="Palla di fuoco").click()
        reader.get_by_role("link", name="Effetto").click()
        reader.get_by_role("link", name="Incendiato").click()
        expect(stash).to_be_in_viewport(ratio=1)
        stash.click()
        expect(reader.get_by_role("link", name="Incendiato")).to_be_in_viewport()
        self.page.go_forward()
        expect(stored).to_be_disabled()
        reader.get_by_role("button", name="Fissa", exact=True).click()
        expect(reader.locator("h1")).to_have_text("Palla di fuoco")
        stash.click()
        expect(reader.locator("h1")).to_have_text("Mago")
        stash.click()
        expect(stored).to_be_disabled()
        expect(reader.locator("h1")).to_have_text("Mago")
        self.page.reload(wait_until="domcontentloaded")
        expect(stored).to_be_disabled()
        reader.get_by_label("Chiudi dettaglio").click()
        expect(self.page.locator(".desk-card h2")).to_have_text(["Incendiato"])
        self.drawer().locator("summary").click()
        expect(self.drawer().locator("li span")).to_have_text(["Palla di fuoco · 2024", "Mago · 2024"])

    def test_reader_moves_a_pinned_passage_to_the_drawer_and_keeps_its_position(self):
        self.page.route("**/dashboard/entry?*", lambda r: r.fulfill(
            content_type="text/html", body="<h1>Goblin guerriero</h1>" + self.entry_html()))
        card = self.goblin_passage()
        title = card.locator("h2 a")
        title.click()
        reader = self.page.get_by_role("dialog")
        expect(reader.get_by_role("button", name="Fissata")).to_be_disabled()
        reader.get_by_role("button", name="Metti da parte").click()
        expect(reader.get_by_role("button", name="Nel cassetto")).to_be_disabled()
        expect(self.page.locator(".desk-card")).to_have_count(0)
        body = reader.locator(".desk-reader-body")
        body.evaluate("el => el.scrollTop = 320")
        self.page.keyboard.press("Escape")
        expect(self.query).to_be_focused()
        self.drawer().locator("summary").click()
        self.drawer().get_by_role("button", name="Ripristina Goblin guerriero").click()
        expect(card.locator("mark")).to_have_text("Fuga agile")
        expect(title).to_have_attribute("data-at", "bonus/1")
        title.click()
        expect(body).to_have_js_property("scrollTop", 320)

    def test_I03_enter_cannot_open_an_old_result(self):
        self.lookup({"name": "Palla di fuoco", "kind": "Incantesimo", "href": "/catalog/spells/5.5e/fireball"})
        self.query.fill("pa")
        expect(self.results.get_by_role("link")).to_have_count(1)
        requests = []
        self.page.route("**/dashboard/passages?*", lambda r: requests.append(r))
        self.query.fill("zzzzz")
        expect(self.results.get_by_role("status")).to_contain_text("Cerco anche nel testo…")
        self.query.press("Enter")
        expect(self.query).to_be_focused()
        requests[0].fulfill(json={"items": []})
        expect(self.results.get_by_role("status")).to_have_text("Nessun risultato")

    def test_I04_arrow_keys_navigate_results(self):
        self.lookup(*({"name": f"Prono {i:02}", "kind": "Voce", "href": f"/catalog/rules/5.5e/{i}"}
                      for i in range(20)))
        self.query.fill("pr")
        self.query.press("ArrowDown")
        links = self.results.get_by_role("link")
        expect(links.first).to_be_focused()
        self.page.keyboard.press("ArrowUp")
        expect(self.query).to_be_focused()
        for _ in range(18):
            self.page.keyboard.press("ArrowDown")
        expect(links.nth(17)).to_be_focused()
        expect(links.nth(17)).to_be_in_viewport()

    def test_I05_enter_uses_focused_link(self):
        path = "/catalog/spells/5.5e/delayed-blast-fireball"
        first = "/catalog/spells/5.5e/fireball"
        self.page.route(self.base + path, lambda r: r.fulfill(body="Ritardata"))
        held = []
        self.page.route("**/dashboard/passages?*", lambda r: held.append(r))
        self.lookup({"name": "Palla di fuoco", "kind": "Incantesimo", "href": first},
                    {"name": "Palla di fuoco ritardata", "kind": "Incantesimo", "href": path})
        self.query.fill("palla")
        self.query.press("ArrowDown")
        self.page.keyboard.press("ArrowDown")
        held[0].fulfill(json={"items": [{"href": first, "match": "Palla", "at": "p1"}]})
        expect(self.results.locator("mark")).to_be_visible()
        self.page.keyboard.press("Enter")
        expect(self.page).to_have_url(self.base + path)

    def test_I06_hover_and_focus_do_not_open_or_fetch_previews(self):
        requests = []
        self.page.on("request", lambda r: requests.append(r.url) if "/dashboard/preview?" in r.url else None)
        self.page.route("**/dashboard/entry?*", lambda r: r.fulfill(
            content_type="text/html", body='<article><h1>Prono</h1><a href="/catalog/rules/5.5e/attack">Attacco</a></article>'))
        self.lookup({"name": "Prono", "kind": "Condizione", "facts": "Movimento limitato",
                     "href": "/catalog/conditions/5.5e/prone"})
        self.query.fill("pr")
        result = self.results.get_by_role("link")
        expect(result).to_contain_text("Movimento limitato")
        result.hover()
        self.query.press("ArrowDown")
        expect(result).to_be_focused()
        expect(self.page.locator(".desk-preview")).to_have_count(0)
        result.press("Shift+Enter")
        title = self.page.locator(".desk-card h2 a")
        title.hover()
        title.focus()
        expect(self.page.locator(".desk-preview")).to_have_count(0)
        title.press("Enter")
        link = self.page.get_by_role("dialog").get_by_role("link", name="Attacco")
        link.hover()
        link.focus()
        expect(self.page.locator(".desk-preview")).to_have_count(0)
        self.page.keyboard.press("Escape")
        expect(title).to_be_focused()
        self.assertEqual(requests, [])

    def test_I07_text_match_opens_at_the_start_of_the_first_tab(self):
        ref = "/catalog/monsters/5.5e/goblin-warrior"
        self.page.route("**/dashboard/passages?*", lambda r: r.fulfill(json={"items": [
            {"href": ref, "match": "Scurovisione", "at": "p2"},
        ]}))

        def entry(route):
            marker = " data-passage" if "at=" in route.request.url else ""
            route.fulfill(content_type="text/html", body=f"""
                <article><h1>Goblin guerriero</h1>
                    <div id="actions" data-catalog-panel="Azioni">Fuga agile</div>
                    <div id="stats" data-catalog-panel="Statistiche">
                        <p style="height:1500px">Caratteristiche</p>
                        <p{marker}>Scurovisione</p>
                    </div>
                </article>""")

        self.page.route("**/dashboard/entry?*", entry)
        self.lookup({"name": "Goblin guerriero", "kind": "Mostro", "href": ref})
        self.query.fill("scurovisione")
        expect(self.results.locator("mark")).to_have_text("Scurovisione")
        self.query.press("ArrowDown")
        with self.page.expect_request("**/dashboard/entry?*") as request:
            self.page.keyboard.press("Enter")
        reader = self.page.locator(".desk-reader-body")
        expect(reader.locator("h1")).to_have_text("Goblin guerriero")
        self.assertEqual(reader.evaluate("el => el.scrollTop"), 0)
        expect(reader.get_by_role("tabpanel", name="Azioni")).to_be_in_viewport()
        self.assertNotIn("at=", request.value.url)

    def test_I12_back_restores_second_page_and_edition(self):
        path = "/catalog/spells/5e/29"
        self.catalog(*({"name": f"Protezione {i:02}", "kind": "Incantesimo", "href": f"/catalog/spells/5e/{i}"}
                       for i in range(32)))
        self.page.route(self.base + path, lambda r: r.fulfill(body="Protezione 29"))
        self.home("?edition=5e")
        self.ready()
        self.query.fill("pr")
        self.page.get_by_role("button", name="Altri risultati").click()
        link = self.page.locator(f'#landing-search-results [href="{path}"]')
        link.scroll_into_view_if_needed()
        link.press("Enter")
        expect(self.page).to_have_url(self.base + path)
        self.page.go_back(wait_until="domcontentloaded")
        self.ready()
        expect(self.page.locator("#landing-search-edition")).to_have_value("5e")
        expect(self.query).to_have_value("pr")
        expect(link).to_be_in_viewport()

    def test_I13_composition_modified_link_and_other_form(self):
        self.lookup({"name": "Prono", "kind": "Condizione", "href": "/catalog/conditions/5.5e/prone"})
        self.query.fill("pr")
        link = self.results.get_by_role("link")
        events = link.evaluate("""link => {
            const form = document.createElement('form');
            document.body.append(form);
            const results = [];
            const record = e => { results.push([e.type, e.defaultPrevented]); e.preventDefault(); };
            window.addEventListener('keydown', record);
            window.addEventListener('click', record);
            window.addEventListener('submit', record);
            document.querySelector('#landing-search-query').dispatchEvent(new KeyboardEvent(
              'keydown', { key: 'Enter', isComposing: true, bubbles: true, cancelable: true }));
            link.dispatchEvent(new MouseEvent('click', { ctrlKey: true, bubbles: true, cancelable: true }));
            form.requestSubmit();
            return results;
        }""")
        self.assertEqual(events, [["keydown", False], ["click", False], ["submit", False]])
        expect(self.query).to_have_value("pr")

    def test_C01_pin_directly_from_results(self):
        path = "/catalog/spells/5.5e/fireball"
        facts = "3° livello · 45 metri · azione"
        self.lookup({"name": "Palla di fuoco", "kind": "Incantesimo", "href": path, "facts": facts})
        self.query.fill("pa")
        before = self.page.url
        save = self.results.get_by_role("button", name="Fissa Palla di fuoco", exact=True)
        expect(save).to_have_text("")
        expect(save).to_have_attribute("title", "Fissa")
        icon = save.locator("svg use")
        expect(icon).to_be_visible()
        expect(self.page.locator(".desk-empty " + icon.get_attribute("href"))).to_be_visible()
        self.results.get_by_role("link").focus()
        expect(self.page.locator(".desk-preview")).to_have_count(0)
        save.click()
        card = self.page.get_by_role("article", name="Palla di fuoco")
        expect(card).to_have_count(1)
        expect(card).to_be_focused()
        expect(card).to_contain_text("Incantesimo · 2024")
        expect(card).to_contain_text(facts)
        expect(card.locator("h2 a")).to_have_attribute("href", path)
        expect(self.page.get_by_text("Cerca una voce e fissala qui")).to_be_hidden()
        expect(icon).to_be_visible()
        self.assertEqual(self.page.url, before)

    def goblin_passage(self):
        path = "/catalog/monsters/5.5e/goblin-warrior"
        action = {"href": path, "at": "bonus/1", "heading": "Azioni bonus", "match": "Fuga agile",
                  "after": " · Il goblin effettua l'azione di Disimpegno o Nascondersi."}
        self.page.route("**/dashboard/passages?*", lambda r: r.fulfill(json={
            "items": [action] if "fuga" in r.request.url else []}))
        self.lookup({"name": "Goblin guerriero", "href": path, "kind": "Mostro", "facts": "CA 15 · PF 10 · GS 1/4"},
                    {"name": "Prono", "href": "/catalog/conditions/5.5e/prone", "kind": "Condizione"})
        self.query.fill("fuga agile")
        expect(self.results.locator("mark")).to_have_text("Fuga agile")
        self.query.press("ArrowDown")
        self.page.keyboard.press("Shift+Enter")
        return self.page.get_by_role("article", name="Goblin guerriero")

    def open_goblin_search_excerpt(self):
        ref = "/catalog/monsters/5e/goblin"
        hit = {"href": ref, "match": "Fuga agile", "at": "bonus/1"}
        self.page.route("**/dashboard/passages?*", lambda r: r.fulfill(json={"items": [hit]}))
        self.page.route("**/dashboard/entry?*", lambda r: r.fulfill(
            content_type="text/html", body='<article><h1>Goblin</h1><p>Fuga agile</p></article>'))
        self.page.route("**/dashboard/preview?*", lambda r: r.fulfill(json={
            **hit, "kind": "Mostro", "available": True, "name": "Goblin", "facts": "CA 15"}))
        self.catalog({"name": "Goblin", "kind": "Mostro", "href": ref, "facts": "CA 15"})
        self.home("?edition=5e")
        self.ready()
        self.query.fill("fuga")
        with self.page.expect_request("**/dashboard/entry?*") as request:
            self.page.locator(".desk-result mark").click()
        self.assertNotIn("at=", request.value.url)
        return hit

    def test_pin_search_excerpt_from_reader(self):
        hit = self.open_goblin_search_excerpt()
        dialog = self.page.get_by_role("dialog")
        dialog.get_by_role("button", name="Fissa", exact=True).click()
        expect(dialog.get_by_role("button", name="Fissata", exact=True)).to_be_disabled()
        self.page.keyboard.press("Escape")
        card = self.page.get_by_role("article", name="Goblin")
        expect(card).to_contain_text("Mostro · 2014")
        expect(card.locator("mark")).to_have_text("Fuga agile")
        expect(card.locator("h2 a")).to_have_attribute("data-at", hit["at"])
        card.locator("h2 a").click()
        expect(dialog.get_by_role("button", name="Fissata", exact=True)).to_be_disabled()

    def test_reader_drawer_preserves_the_search_excerpt_across_reload(self):
        hit = self.open_goblin_search_excerpt()
        reader = self.page.get_by_role("dialog")
        reader.get_by_role("button", name="Metti da parte").click()
        expect(reader.get_by_role("button", name="Nel cassetto")).to_be_disabled()
        self.page.keyboard.press("Escape")
        expect(self.page.locator(".desk-result")).to_be_focused()
        self.page.reload(wait_until="domcontentloaded")
        self.drawer().locator("summary").click()
        self.drawer().get_by_role("button", name="Ripristina Goblin").click()
        card = self.page.get_by_role("article", name="Goblin")
        expect(card).to_contain_text("Mostro · 2014")
        expect(card.locator("mark")).to_have_text(hit["match"])
        expect(card.locator("h2 a")).to_have_attribute("data-at", hit["at"])

    def test_C02_pin_freezes_the_bonus_action(self):
        card = self.goblin_passage()
        self.query.fill("prono")
        expect(self.results.get_by_text("Prono", exact=True)).to_be_visible()
        expect(card).to_contain_text("CA 15 · PF 10 · GS 1/4")
        expect(card).to_contain_text("Azioni bonus")
        expect(card.locator("mark")).to_have_text("Fuga agile")
        expect(card).to_contain_text("Il goblin effettua l'azione di Disimpegno o Nascondersi.")

    def test_C03_shortcut_pins_current_reference(self):
        self.lookup(*({"name": name, "kind": "Voce", "href": "/catalog/rules/5.5e/" + slug}
                      for name, slug in (("Prono", "prono"), ("Prova", "prova"), ("Vantaggio", "vantaggio"))))
        self.query.fill("pr")
        self.query.press("Shift+Enter")
        expect(self.page.get_by_role("article", name="Prono")).to_be_focused()
        self.query.focus()
        self.query.press("ArrowDown")
        self.page.keyboard.press("ArrowDown")
        self.page.keyboard.press("Shift+Enter")
        expect(self.page.get_by_role("article", name="Prova")).to_be_focused()
        self.query.fill("va")
        self.query.press("ArrowDown")
        self.page.keyboard.press("Tab")
        expect(self.results.get_by_role("button", name="Fissa Vantaggio")).to_be_focused()
        self.page.keyboard.press("Enter")
        expect(self.page.get_by_role("article", name="Vantaggio")).to_be_focused()
        expect(self.page.get_by_role("article")).to_have_count(3)

    def test_C04_identity_includes_kind(self):
        self.lookup({"name": "Scudo", "kind": "Incantesimo", "href": "/catalog/spells/5.5e/shield"},
                    {"name": "Scudo", "kind": "Equipaggiamento", "href": "/catalog/equipment/5.5e/shield"})
        self.query.fill("sc")
        cards = self.page.get_by_role("article", name="Scudo")
        spell = self.results.locator(".desk-hit").filter(has_text="Incantesimo").get_by_role("button", name="Fissa Scudo")
        spell.click()
        spell.click()
        expect(cards).to_have_count(1)
        expect(cards).to_be_focused()
        self.results.locator(".desk-hit").filter(has_text="Equipaggiamento").get_by_role("button", name="Fissa Scudo").click()
        expect(cards).to_have_count(2)
        expect(cards.first).to_contain_text("Incantesimo")
        expect(cards.last).to_contain_text("Equipaggiamento")
        spell.click()
        expect(cards.first).to_be_focused()

    def entry_html(self, passage="Fuga agile"):
        return ("<h3>Caratteristiche</h3>" + "<p>Una caratteristica</p>" * 80
                + f"<p data-passage>{passage}</p>" + "<p>Dettaglio completo</p>" * 80)

    def test_C05_open_pinned_action_in_reader(self):
        requests = []
        self.page.route("**/dashboard/entry?*", lambda r: requests.append(r))
        card = self.goblin_passage()
        before = self.page.url
        title = card.get_by_role("link", name="Goblin guerriero")
        expect(title).to_have_attribute("href", "/catalog/monsters/5.5e/goblin-warrior")
        expect(card.get_by_role("button", name="Espandi")).to_have_count(0)
        self.assertEqual(len(requests), 0)
        with self.page.expect_request("**/dashboard/entry?*"):
            title.click()
        self.assertIn("at=bonus%2F1", requests[0].request.url)
        requests[0].fulfill(content_type="text/html", body=self.entry_html())
        reader = self.page.get_by_role("dialog")
        expect(reader.locator("[data-passage]")).to_be_in_viewport()
        expect(reader).to_contain_text("Caratteristiche")
        expect(reader).to_contain_text("Dettaglio completo")
        reader.get_by_label("Chiudi dettaglio").click()
        expect(title).to_be_focused()
        expect(card.locator("mark")).to_have_text("Fuga agile")
        expect(card).not_to_contain_text("Dettaglio completo")
        self.assertEqual(self.page.url, before)

    def test_C06_open_rule_at_pinned_passage(self):
        ref = "/catalog/rules/5.5e/combat"
        self.page.route("**/dashboard/passages?*", lambda r: r.fulfill(json={"items": [
            {"href": ref, "match": "i gradi non sono cumulativi", "heading": "Copertura", "at": "copertura"},
        ]}))
        self.page.route("**/dashboard/entry?*", lambda r: r.fulfill(
            content_type="text/html", body=self.entry_html("Copertura")))
        self.lookup({"name": "Combattimento", "kind": "Regola", "href": ref})
        self.query.fill("i gradi non sono cumulativi")
        self.results.get_by_role("button", name="Fissa Combattimento").click()
        card = self.page.get_by_role("article", name="Combattimento")
        with self.page.expect_request("**/dashboard/entry?*") as request:
            card.get_by_role("link", name="Combattimento").click()
        self.assertIn("ref=%2Fcatalog%2Frules%2F5.5e%2Fcombat", request.value.url)
        self.assertIn("at=copertura", request.value.url)
        selected = self.page.get_by_role("dialog").locator("[data-passage]")
        expect(selected).to_have_text("Copertura")
        expect(selected).to_be_in_viewport()

    @unittest.skipUnless(os.getenv("BASE_URL"), "requires both imported editions")
    def test_reload_keeps_search_at_the_start_and_pins_at_the_passage(self):
        phrase = "i gradi non sono cumulativi"
        path = "/catalog/rules/5.5e/combat"
        self.home("?edition=5.5e")
        self.ready()
        self.query.fill(phrase)
        self.page.locator(f'.desk-result[href="{path}"] mark').click()
        reader = self.page.locator("#desk-reader")
        title = reader.get_by_role("heading", name="Combattimento", level=1)
        expect(title).to_be_in_viewport()
        self.page.reload(wait_until="domcontentloaded")
        expect(title).to_be_in_viewport()
        expect(reader.locator("[data-passage]")).to_have_count(0)
        reader.get_by_role("button", name="Fissa", exact=True).click()
        self.page.keyboard.press("Escape")
        self.page.locator(f'.desk-card a[href="{path}"]').click()
        selected = reader.locator("[data-passage] mark").first
        expect(selected).to_be_in_viewport()
        expect(selected).to_have_text(phrase)
        self.page.reload(wait_until="domcontentloaded")
        expect(selected).to_be_in_viewport()
        expect(selected).to_have_text(phrase)
        self.page.keyboard.press("Escape")
        expect(reader).to_be_hidden()
        expect(self.query).to_have_value(phrase)

    @unittest.skipUnless(os.getenv("BASE_URL"), "requires both imported editions")
    def test_reload_keeps_server_article_when_highlighting_is_offline(self):
        path = "/catalog/rules/5.5e/combat"
        self.page.goto(self.base + path, wait_until="domcontentloaded")
        self.page.evaluate("""() => {
            const state = history.state;
            state.reader.at = 'previous-match';
            history.replaceState(state, '');
        }""")
        self.page.route("**/dashboard/entry?*", lambda r: r.fulfill(status=503))
        self.page.reload(wait_until="domcontentloaded")
        reader = self.page.locator("#desk-reader")
        expect(reader.get_by_role("status")).to_contain_text("evidenziare")
        expect(reader.locator("article h1")).to_have_text("Combattimento")
        expect(reader.locator("article")).to_contain_text("i gradi non sono cumulativi")
        self.page.keyboard.press("Escape")
        expect(reader).to_be_hidden()

    def test_C07_retry_reading_without_losing_the_pinned_excerpt(self):
        attempts = []

        def entry(route):
            attempts.append(route.request.url)
            if len(attempts) == 1:
                route.fulfill(status=503)
            else:
                route.fulfill(content_type="text/html", body=self.entry_html())

        self.page.route("**/dashboard/entry?*", entry)
        card = self.goblin_passage()
        card.locator("h2 a").click()
        reader = self.page.get_by_role("dialog")
        expect(reader.get_by_role("alert")).to_contain_text("non disponibile")
        reader.get_by_role("button", name="Riprova").click()
        expect(reader.locator("[data-passage]")).to_be_in_viewport()
        expect(reader.get_by_role("alert")).to_have_count(0)
        self.page.keyboard.press("Escape")
        expect(card).to_contain_text("CA 15 · PF 10 · GS 1/4")
        expect(card.locator("mark")).to_have_text("Fuga agile")
        self.assertEqual(attempts, [attempts[0]] * 2)

    def pin_names(self, *names):
        self.lookup(*({"name": name, "kind": "Glossario", "href": "/catalog/rules/5.5e/" + name.lower()}
                      for name in names))
        for name in names:
            self.query.fill(name[:2].lower())
            self.results.get_by_role("button", name="Fissa " + name, exact=True).click()
        return [self.page.get_by_role("article", name=name, exact=True) for name in names]

    def test_D01_find_the_same_card_on_the_table_and_in_the_drawer(self):
        card, = self.pin_names("Prono")
        self.query.fill("p")
        self.results.get_by_role("button", name="Colonna 1").click()
        expect(card).to_be_focused()
        card.get_by_role("button", name="Metti da parte").click()
        self.results.get_by_role("button", name="Nel cassetto").click()
        restore = self.drawer().get_by_role("button", name="Ripristina Prono")
        expect(restore).to_be_focused()
        self.drawer().get_by_role("button", name="Chiudi Prono").click()
        expect(self.results.get_by_text("Nel cassetto")).to_have_count(0)
        expect(self.results.get_by_role("link")).to_have_count(1)
        expect(self.query).to_have_value("p")

    def dragons(self):
        self.page.route("**/dashboard/passages?*", lambda r: r.fulfill(json={"items": []}))
        self.page.route("**/dashboard/preview?*", lambda r: r.fulfill(json={"kind": "Mostro", "facts": "CA 19"}))
        self.lookup(*({"name": "Drago " + color, "kind": "Mostro", "facts": "CA 19",
                       "href": "/catalog/monsters/5.5e/dragon-" + color}
                      for color in ("rosso", "verde", "bianco")))
        self.query.fill("drago")

    def move_by_key(self, source, name, *keys):
        source.get_by_role("button", name="Sposta " + name, exact=True).press("Space")
        for key in (*keys, "Enter"):
            self.page.keyboard.press(key)

    def test_D02_an_empty_first_column_survives_reload(self):
        self.dragons()
        self.move_by_key(self.results, "Drago rosso", "ArrowRight")
        card = self.page.get_by_role("article", name="Drago rosso")
        expect(card).to_be_focused()
        before = card.bounding_box()
        self.assertGreater(before["x"], 800)
        expect(self.results.get_by_role("button", name="Colonna 2")).to_be_visible()
        self.page.reload(wait_until="domcontentloaded")
        self.ready()
        self.assertAlmostEqual(card.bounding_box()["x"], before["x"], delta=1)
        expect(self.results.get_by_role("button", name="Colonna 2")).to_be_visible()
        self.move_by_key(self.results, "Drago rosso", "ArrowLeft")
        expect(card).to_have_count(1)
        self.assertLess(card.bounding_box()["x"], 400)
        expect(self.results.get_by_role("button", name="Colonna 1")).to_be_visible()

    def test_D03_reorder_a_card_without_losing_the_reading_position(self):
        requests = []

        def entry(route):
            requests.append(route.request.url)
            route.fulfill(content_type="text/html", body=self.entry_html())

        self.page.route("**/dashboard/entry?*", entry)
        self.dragons()
        for color in ("rosso", "verde"):
            self.results.get_by_role("button", name="Fissa Drago " + color).click()
        self.move_by_key(self.results, "Drago bianco", "ArrowRight")
        red = self.page.get_by_role("article", name="Drago rosso")
        green = self.page.get_by_role("article", name="Drago verde")
        white = self.page.get_by_role("article", name="Drago bianco")
        right = white.bounding_box()
        green.locator("h2 a").click()
        reading = self.page.locator(".desk-reader-body")
        expect(reading.locator("[data-passage]")).to_be_in_viewport()
        reading.evaluate("el => el.scrollTop = 320")
        self.page.keyboard.press("Escape")
        expect(green.locator("h2 a")).to_be_focused()
        self.assertAlmostEqual(red.bounding_box()["x"], green.bounding_box()["x"], delta=1)
        self.assertEqual(right, white.bounding_box())
        self.move_by_key(green, "Drago verde", "ArrowUp")
        expect(self.page.locator(".desk-card h2")).to_have_text(["Drago verde", "Drago rosso", "Drago bianco"])
        self.assertEqual(right, white.bounding_box())
        self.move_by_key(green, "Drago verde", "ArrowRight")
        self.assertEqual(len(requests), 1)
        self.assertAlmostEqual(right["x"], green.bounding_box()["x"], delta=1)
        expect(green).to_be_in_viewport(ratio=0.99)
        green.locator("h2 a").click()
        expect(reading.locator("[data-passage]")).to_be_visible()
        self.assertEqual(reading.evaluate("el => el.scrollTop"), 320)

    def test_D04_pin_uses_the_first_roomy_column_until_the_table_is_cleared(self):
        self.dragons()
        self.move_by_key(self.results, "Drago rosso", "ArrowRight")
        self.results.get_by_role("button", name="Fissa Drago verde").click()
        red = self.page.get_by_role("article", name="Drago rosso")
        green = self.page.get_by_role("article", name="Drago verde")
        self.assertLess(green.bounding_box()["x"], red.bounding_box()["x"])
        green.locator(".desk-card-facts").evaluate("el => el.textContent = 'Descrizione '.repeat(500)")
        self.results.get_by_role("button", name="Fissa Drago bianco").click()
        white = self.page.get_by_role("article", name="Drago bianco")
        self.assertEqual(red.bounding_box()["x"], white.bounding_box()["x"])
        for card in (green, white, red):
            card.get_by_role("button", name="Chiudi", exact=True).click()
        expect(self.page.locator(".desk-empty")).to_be_visible()
        self.assertEqual(self.page.evaluate("JSON.parse(localStorage['desk.workspace']).row"), [])

    def test_D05_arrange_the_drawer_by_keyboard_and_restore_to_a_column(self):
        self.dragons()
        self.move_by_key(self.results, "Drago rosso", "ArrowDown")
        summary = self.drawer().locator("summary")
        expect(summary).to_contain_text("Cassetto (1)")
        expect(summary).to_be_focused()
        self.results.get_by_role("button", name="Fissa Drago verde").click()
        card = self.page.get_by_role("article", name="Drago verde")
        self.move_by_key(card, "Drago verde", "ArrowDown")
        expect(card).to_have_count(0)
        summary.click()
        self.move_by_key(self.drawer(), "Drago verde", "ArrowUp")
        expect(self.drawer().locator("li span")).to_have_text(["Drago verde · 2024", "Drago rosso · 2024"])
        self.page.reload(wait_until="domcontentloaded")
        self.ready()
        summary.click()
        expect(self.drawer().locator("li span")).to_have_text(["Drago verde · 2024", "Drago rosso · 2024"])
        self.move_by_key(self.drawer(), "Drago verde", "ArrowLeft")
        expect(card).to_be_focused()
        expect(self.results.get_by_role("button", name="Colonna 2")).to_be_visible()
        expect(summary).to_contain_text("Cassetto (1)")

    def test_D06_remove_only_on_confirmation_without_changing_the_search(self):
        self.dragons()
        self.results.get_by_role("button", name="Fissa Drago rosso").click()
        red = self.page.get_by_role("article", name="Drago rosso")
        grip = red.get_by_role("button", name="Sposta Drago rosso")
        before = self.page.evaluate("localStorage['desk.workspace']")
        grip.press("Space")
        self.page.keyboard.press("ArrowLeft")
        status = self.page.locator("#desk-move-status")
        expect(status).to_contain_text("Rimuovi dal tavolo")
        self.page.keyboard.press("Escape")
        expect(grip).to_be_focused()
        self.assertEqual(self.page.evaluate("localStorage['desk.workspace']"), before)
        self.move_by_key(red, "Drago rosso", "ArrowLeft")
        expect(red).to_have_count(0)
        expect(self.results.get_by_role("link")).to_have_count(3)
        self.move_by_key(self.results, "Drago verde", "ArrowDown")
        self.query.fill("rosso")
        before = self.base + "/?edition=5.5e&q=rosso"
        expect(self.page).to_have_url(before)
        self.drawer().locator("summary").click()
        self.move_by_key(self.drawer(), "Drago verde", "ArrowLeft", "ArrowLeft", "ArrowLeft")
        expect(self.drawer().locator("summary")).to_contain_text("Cassetto (0)")
        expect(self.query).to_be_focused()
        expect(self.query).to_have_value("rosso")
        expect(self.results.get_by_role("link")).to_have_count(1)
        expect(self.page).to_have_url(before)

    def point(self, locator, x=0.5, y=0.5):
        box = locator.bounding_box()
        return box["x"] + box["width"] * x, box["y"] + box["height"] * y

    def drag(self, source, name, target, x=0.5, y=0.5):
        grip = source.get_by_role("button", name="Sposta " + name, exact=True)
        grip.scroll_into_view_if_needed()
        self.page.mouse.move(*self.point(grip))
        self.page.mouse.down()
        self.page.mouse.move(*self.point(target, x, y), steps=8)
        self.page.mouse.up()

    def test_D07_drag_a_dragon_through_the_workspace(self):
        self.page.route("**/dashboard/entry?*", lambda r: r.fulfill(content_type="text/html", body=self.entry_html()))
        self.dragons()
        table = self.page.locator(".desk-table")
        summary = self.drawer().locator("summary")
        red = self.page.get_by_role("article", name="Drago rosso")
        self.drag(self.results, "Drago rosso", table, x=0.75)
        expect(red).to_be_visible()
        self.assertGreater(red.bounding_box()["x"], 800)
        expect(self.results.get_by_role("button", name="Colonna 2")).to_be_visible()
        self.page.reload(wait_until="domcontentloaded")
        self.ready()
        self.assertGreater(red.bounding_box()["x"], 800)
        red.locator("h2 a").click()
        expect(self.page.locator(".desk-reader-body [data-passage]")).to_be_in_viewport()
        self.page.keyboard.press("Escape")
        expect(red.locator("h2 a")).to_be_focused()
        self.drag(red, "Drago rosso", summary)
        expect(summary).to_contain_text("Cassetto (1)")
        expect(self.drawer().locator("ul")).to_be_hidden()
        expect(self.results.get_by_role("button", name="Nel cassetto")).to_be_visible()
        self.drag(self.results, "Drago rosso", table, x=0.25)
        expect(summary).to_contain_text("Cassetto (0)")
        expect(red).to_have_count(1)
        self.assertLess(red.bounding_box()["x"], 400)
        self.drag(red, "Drago rosso", self.results)
        expect(red).to_have_count(0)
        expect(self.results.get_by_role("link")).to_have_count(3)
        expect(self.query).to_have_value("drago")
        expect(self.results.locator(".desk-location:visible")).to_have_count(0)

    def test_D08_preview_the_drop_only_after_moving_six_pixels_and_cancel_without_writing(self):
        self.dragons()
        grip = self.results.get_by_role("button", name="Sposta Drago rosso")
        x, y = self.point(grip)
        mouse = self.page.mouse
        mouse.move(x, y)
        mouse.down()
        mouse.move(x + 5, y)
        floating = self.page.locator(".desk-float")
        expect(floating).to_have_count(0)
        mouse.move(x + 6, y)
        expect(floating).to_contain_text("Drago rosso")
        expect(floating).to_contain_text("Mostro")
        expect(floating).to_have_attribute("aria-hidden", "true")
        mouse.move(*self.point(self.page.locator(".desk-table"), x=0.75))
        slot = self.page.locator(".desk-slot")
        expect(slot).to_be_in_viewport()
        self.assertGreater(slot.bounding_box()["x"], 800)
        expect(self.page.get_by_role("article")).to_have_count(0)
        self.page.keyboard.press("Escape")
        mouse.up()
        expect(floating).to_have_count(0)
        expect(slot).to_have_count(0)
        expect(grip).to_be_focused()
        self.assertIsNone(self.page.evaluate("localStorage.getItem('desk.workspace')"))

    def test_D09_transform_the_held_reference_unless_motion_is_reduced(self):
        self.dragons()
        self.page.evaluate("""() => {
            window.flights = [];
            const animate = Element.prototype.animate;
            Element.prototype.animate = function(...args) {
                const animation = animate.apply(this, args);
                if (this.matches('.desk-float')) {
                    const frames = animation.effect.getKeyframes();
                    flights.push({duration: animation.effect.getTiming().duration,
                                  start: parseFloat(frames[0].width), end: parseFloat(frames.at(-1).width)});
                }
                return animation;
            };
        }""")
        table = self.page.locator(".desk-table")
        self.drag(self.results, "Drago rosso", table, x=0.25)
        flights = self.page.evaluate("flights")
        self.assertTrue(any(120 <= f["duration"] <= 160 for f in flights), flights)
        self.assertTrue(any(220 <= f["duration"] <= 300 and f["end"] > f["start"] for f in flights), flights)
        expect(self.page.locator(".desk-float")).to_have_count(0)
        red = self.page.get_by_role("article", name="Drago rosso")
        self.drag(red, "Drago rosso", self.drawer().locator("summary"))
        expect(self.page.locator(".desk-float")).to_have_count(0)
        landing = self.page.evaluate("flights.at(-1)")
        self.assertLess(landing["end"], landing["start"])
        self.page.emulate_media(reduced_motion="reduce")
        self.page.evaluate("flights.length = 0")
        self.drag(self.results, "Drago rosso", table, x=0.75)
        expect(red).to_be_in_viewport()
        self.assertEqual(self.page.evaluate("flights"), [])

    def test_D10_make_space_without_changing_the_order_until_release(self):
        self.dragons()
        for color in ("rosso", "verde"):
            self.results.get_by_role("button", name="Fissa Drago " + color).click()
        green = self.page.get_by_role("article", name="Drago verde")
        before = green.bounding_box()
        mouse = self.page.mouse
        mouse.move(*self.point(self.results.get_by_role("button", name="Sposta Drago bianco")))
        mouse.down()
        mouse.move(*self.point(green, y=0.15), steps=6)
        slot = self.page.locator(".desk-slot")
        expect(slot).to_contain_text("Posizione 2")
        self.page.wait_for_function("""top =>
            document.querySelectorAll('.desk-card')[1].getBoundingClientRect().top >= top""",
            arg=before["y"] + slot.bounding_box()["height"])
        expect(self.page.locator(".desk-card h2")).to_have_text(["Drago rosso", "Drago verde"])
        mouse.up()
        expect(self.page.locator(".desk-card h2")).to_have_text(["Drago rosso", "Drago bianco", "Drago verde"])
        expect(slot).to_have_count(0)

    def test_D11_reach_a_column_off_screen_and_scroll_an_open_drawer(self):
        names = ("Prono", "Vantaggio", "Attacco", "Scudo", "Fuga", "Luce", "Dardo", "Riposo", "Corda")
        cards = self.pin_names(*names)
        self.query.fill("pr")
        self.query.press("Shift+Enter")
        deck = self.page.locator(".desk-cards")
        self.assertEqual(deck.evaluate("el => el.scrollLeft"), 0)
        mouse = self.page.mouse
        mouse.move(*self.point(cards[0].locator(".desk-grip")))
        mouse.down()
        mouse.move(*self.point(deck, x=0.99), steps=4)
        self.page.wait_for_function("() => document.querySelector('.desk-cards').scrollLeft > 400")
        mouse.up()
        expect(self.results.get_by_role("button", name="Colonna 3")).to_be_visible()
        for card in cards:
            card.get_by_role("button", name="Metti da parte").click()
        self.drawer().locator("summary").click()
        entries = self.drawer().locator("ul")
        mouse.move(*self.point(entries.locator(".desk-grip").first))
        mouse.down()
        mouse.move(*self.point(entries, y=0.96), steps=4)
        self.page.wait_for_function("() => document.querySelector('.desk-drawer ul').scrollTop > 80")
        mouse.up()
        self.assertEqual(self.page.evaluate("[scrollX, scrollY]"), [0, 0])

    def test_D12_move_a_mobile_card_after_its_neighbor_in_another_desktop_column(self):
        self.touch_page()
        self.page.set_viewport_size({"width": 1366, "height": 768})
        self.dragons()
        self.move_by_key(self.results, "Drago rosso", "ArrowRight")
        for color in ("verde", "bianco"):
            self.results.get_by_role("button", name="Fissa Drago " + color).click()
        self.page.set_viewport_size({"width": 390, "height": 844})
        deck = self.page.locator(".desk-cards")
        white = self.page.get_by_role("article", name="Drago bianco")
        expect(white).to_be_in_viewport(ratio=0.99)
        grip = white.locator(".desk-grip")
        expect(grip).to_have_css("touch-action", "none")
        start = self.point(grip)
        edge = self.point(deck, x=0.98, y=0.2)
        end = self.point(deck, x=0.8, y=0.15)
        if self.browser.browser_type.name == "chromium":
            # Playwright's touchscreen API has tap only. Exercise a real touch drag via CDP.
            cdp = self.page.context.new_cdp_session(self.page)
            self.addCleanup(cdp.detach)

            def touch(kind, point=None):
                cdp.send("Input.dispatchTouchEvent", {"type": kind, "touchPoints":
                         [{"x": point[0], "y": point[1]}] if point else []})

            touch("touchStart", start)
            touch("touchMove", edge)
        else:
            self.page.mouse.move(*start)
            self.page.mouse.down()
            self.page.mouse.move(*edge)

        self.page.wait_for_function("() => document.querySelector('.desk-cards').scrollLeft > 740", timeout=5000)
        if self.browser.browser_type.name == "chromium":
            touch("touchMove", end)
            touch("touchEnd")
        else:
            self.page.mouse.move(*end)
            self.page.mouse.up()
        expect(deck.locator("h2")).to_have_text(["Drago verde", "Drago rosso", "Drago bianco"])
        expect(white).to_be_in_viewport(ratio=0.99)
        expect(self.page.locator(".desk-switch")).to_contain_text("3 / 3")
        # A neighbor sliding across pages would obscure the newly focused card.
        self.assertTrue(deck.locator(".desk-card").evaluate_all("""cards =>
            cards.every(card => getComputedStyle(card).transform === 'none')"""))
        self.page.set_viewport_size({"width": 1366, "height": 768})
        red = self.page.get_by_role("article", name="Drago rosso")
        green = self.page.get_by_role("article", name="Drago verde")
        self.assertAlmostEqual(white.bounding_box()["x"], red.bounding_box()["x"], delta=1)
        self.assertLess(green.bounding_box()["x"], red.bounding_box()["x"])

    def test_D13_a_partial_result_can_finish_its_drag_after_the_index_arrives(self):
        names = []
        self.page.route("**/dashboard/names?*", lambda r: names.append(r))
        self.page.route("**/catalog-search?*", lambda r: r.fulfill(json=[{
            "name": "Berserker", "kind": "Sottoclasse", "excerpt_match": "Berserker",
            "href": "/catalog/subclasses/5e/berserker?class_slug=barbarian"
        }]))
        self.page.route("**/dashboard/preview?*", lambda r: r.fulfill(json={"kind": "Sottoclasse"}))
        self.page.route("**/dashboard/passages?*", lambda r: r.fulfill(json={"items": []}))
        self.home("?edition=5e")
        self.query.fill("berserker")
        results = self.page.locator("#landing-search-results")
        expect(results.locator("mark")).to_have_text("Berserker")
        mouse = self.page.mouse
        mouse.move(*self.point(results.get_by_role("button", name="Sposta Berserker")))
        mouse.down()
        mouse.move(600, 150)
        path = "/catalog/subclasses/5e/berserker?class_slug=barbarian"
        names[0].fulfill(json={"items": [{"name": "Berserker", "kind": "Sottoclasse", "href": path}]})
        self.ready()
        mouse.move(1100, 150)
        mouse.up()
        card = self.page.get_by_role("article", name="Berserker")
        expect(card).to_contain_text("Sottoclasse · 2014")
        expect(card.get_by_role("link", name="Berserker")).to_have_attribute("href", path)
        expect(results.get_by_role("button", name="Colonna 2")).to_be_visible()

    def test_D14_long_titles_stay_legible_at_the_edge_of_a_phone(self):
        self.touch_page()
        self.page.set_default_timeout(4000)
        name = "Drago rosso adulto delle montagne settentrionali"
        self.lookup({"name": name, "kind": "Mostro", "href": "/catalog/monsters/5.5e/adult-red-dragon",
                     "facts": "CA 19 · PF 256 · GS 17"})
        self.query.fill("dr")
        self.page.mouse.move(*self.point(self.results.locator(".desk-grip")))
        self.page.mouse.down()
        self.page.mouse.move(388, 842, steps=4)
        floating = self.page.locator(".desk-float")
        expect(floating).to_be_in_viewport(ratio=0.99)
        self.assertTrue(floating.locator("strong").evaluate("el => el.scrollWidth <= el.clientWidth"))
        box = floating.bounding_box()
        self.assertLessEqual(box["y"] + box["height"], self.drawer().bounding_box()["y"])
        self.page.mouse.up()
        expect(self.drawer().locator("summary")).to_contain_text("Cassetto (1)")
        self.drawer().locator("summary").click()
        self.assertTrue(self.page.evaluate("document.documentElement.scrollWidth <= innerWidth"))

    def test_D15_the_first_card_lands_where_the_placeholder_was(self):
        self.dragons()
        grip = self.results.get_by_role("button", name="Sposta Drago rosso")
        self.page.mouse.move(*self.point(grip))
        self.page.mouse.down()
        self.page.mouse.move(*self.point(self.page.locator(".desk-table"), x=0.75))
        slot = self.page.locator(".desk-slot").bounding_box()
        self.page.mouse.up()
        card = self.page.get_by_role("article", name="Drago rosso").bounding_box()
        for measure in ("x", "y", "width"):
            self.assertAlmostEqual(slot[measure], card[measure], delta=1)

    def test_D16_keep_the_selected_slot_across_a_late_preview(self):
        requests, errors = [], []
        self.page.on("pageerror", lambda error: errors.append(str(error)))
        self.dragons()
        for color in ("rosso", "verde"):
            self.results.get_by_role("button", name="Fissa Drago " + color).click()
        red = self.page.get_by_role("article", name="Drago rosso")
        self.page.route("**/dashboard/preview?*dragon-rosso*", lambda r: requests.append(r))
        with self.page.expect_request("**/dashboard/preview?*dragon-rosso*"):
            self.page.reload(wait_until="domcontentloaded")
        self.ready()
        self.results.get_by_role("button", name="Sposta Drago bianco").press("Space")
        self.page.keyboard.press("ArrowUp")
        expect(self.page.locator(".desk-slot")).to_contain_text("Colonna 1 · Posizione 2")
        requests[0].fulfill(json={"kind": "Mostro", "facts": "Descrizione " * 500})
        expect(red.locator(".desk-card-facts")).to_contain_text("Descrizione")
        self.page.keyboard.press("Enter")
        self.assertEqual(errors, [])
        expect(self.page.locator(".desk-card h2")).to_have_text(["Drago rosso", "Drago bianco", "Drago verde"])
        expect(self.results.get_by_role("button", name="Colonna 1")).to_have_count(3)

    def test_D17_clicking_back_into_search_cancels_the_keyboard_move(self):
        self.dragons()
        self.results.get_by_role("button", name="Sposta Drago rosso").press("Space")
        expect(self.page.locator(".desk-slot")).to_be_visible()
        self.query.click()
        self.query.press("End")
        self.page.keyboard.type(" verde")
        self.assertEqual(self.query.input_value(), "drago verde")
        expect(self.page.locator(".desk-slot")).to_have_count(0)
        expect(self.query).to_be_focused()
        self.assertIsNone(self.page.evaluate("localStorage.getItem('desk.workspace')"))

    def test_D18_follow_keyboard_destinations_beyond_the_visible_columns(self):
        cards = self.pin_names("Prono", "Vantaggio", "Attacco", "Scudo", "Fuga", "Luce", "Dardo", "Riposo", "Corda")
        deck = self.page.locator(".desk-cards")
        grip = cards[0].locator(".desk-grip")
        grip.focus()
        expect(grip).to_be_in_viewport()
        initial = deck.evaluate("el => el.scrollLeft")
        grip.press("Space")
        self.page.keyboard.press("ArrowRight")
        self.page.keyboard.press("ArrowRight")
        slot = self.page.locator(".desk-slot")
        expect(slot).to_contain_text("Colonna 3")
        self.assertLessEqual(slot.bounding_box()["x"] + slot.bounding_box()["width"],
                             deck.bounding_box()["x"] + deck.bounding_box()["width"])
        self.assertGreater(deck.evaluate("el => el.scrollLeft"), initial)
        self.page.keyboard.press("Escape")
        expect(grip).to_be_focused()
        expect(grip).to_be_in_viewport()
        self.assertEqual(deck.evaluate("el => el.scrollLeft"), initial)

    def test_D19_escape_cancels_even_before_the_drag_threshold(self):
        self.dragons()
        grip = self.results.get_by_role("button", name="Sposta Drago rosso")
        self.page.mouse.move(*self.point(grip))
        self.page.mouse.down()
        self.page.keyboard.press("Escape")
        self.page.mouse.move(*self.point(self.page.locator(".desk-table")))
        self.page.mouse.up()
        self.assertEqual(self.page.locator(".desk-card").count(), 0)
        self.assertIsNone(self.page.evaluate("localStorage.getItem('desk.workspace')"))
        expect(self.query).to_have_value("drago")

    def test_D20_the_held_title_changes_shape_before_release(self):
        self.dragons()
        grip = self.results.get_by_role("button", name="Sposta Drago rosso")
        x, y = self.point(grip)
        mouse = self.page.mouse
        mouse.move(x, y)
        mouse.down()
        mouse.move(x + 12, y)
        floating = self.page.locator(".desk-float")
        initial = floating.evaluate("el => el.offsetWidth")
        deck = self.page.locator(".desk-table")
        mouse.move(*self.point(deck, x=0.99))
        expect(floating).to_be_in_viewport(ratio=0.99)
        self.page.wait_for_function("width => document.querySelector('.desk-float').offsetWidth > width",
                                    arg=initial)
        expect(floating.locator("strong")).to_have_text("Drago rosso")
        mouse.move(*self.point(self.drawer().locator("summary"), x=0.99))
        self.page.wait_for_function("width => document.querySelector('.desk-float').offsetWidth < width",
                                    arg=initial)
        expect(floating).to_be_in_viewport(ratio=0.99)
        expect(floating.locator("strong")).to_be_visible()
        expect(self.drawer().locator("summary")).to_contain_text("Cassetto (0)")
        mouse.up()
        expect(self.drawer().locator("summary")).to_contain_text("Cassetto (1)")
        expect(floating).to_have_count(0)

    def test_D21_follow_keyboard_positions_inside_tall_lists_and_cancel(self):
        names = ("Prono", "Attacco", "Vantaggio", "Scudo", "Fuga", "Luce")
        self.lookup(*({"name": name, "kind": "Glossario", "href": "/catalog/rules/5.5e/" + name.lower()}
                      for name in names))
        for name in names:
            self.query.fill(name[:2].lower())
            self.move_by_key(self.results, name)

        def move_to_bottom(parent):
            grip = parent.locator(".desk-grip").first
            grip.focus()
            expect(grip).to_be_in_viewport()
            top = parent.evaluate("el => el.scrollTop")
            grip.press("Space")
            for _ in names[1:]:
                self.page.keyboard.press("ArrowDown")
            expect(self.page.locator(".desk-slot")).to_contain_text("Posizione 6")
            self.assertGreater(parent.evaluate("el => el.scrollTop"), top)
            self.page.keyboard.press("Escape")
            self.assertEqual(parent.evaluate("el => el.scrollTop"), top)
            expect(grip).to_be_in_viewport()

        move_to_bottom(self.page.locator(".desk-column").first)
        for _ in names:
            self.page.get_by_role("button", name="Metti da parte").first.click()
        self.drawer().locator("summary").click()
        move_to_bottom(self.drawer().locator("ul"))

    def test_D22_returning_to_the_same_position_keeps_automatic_wrapping(self):
        self.dragons()
        self.results.get_by_role("button", name="Fissa Drago rosso").click()
        red = self.page.get_by_role("article", name="Drago rosso")
        before = self.page.evaluate("localStorage['desk.workspace']")
        self.drag(red, "Drago rosso", red)
        self.assertEqual(self.page.evaluate("localStorage['desk.workspace']"), before)
        expect(self.page.locator(".desk-column")).to_have_count(0)
        expect(red).to_be_in_viewport()
        expect(self.page.locator(".desk-slot")).to_have_count(0)

    def test_D23_drop_over_another_result_without_opening_it(self):
        self.dragons()
        green = self.results.get_by_role("link", name="Drago verde")
        for motion in ("no-preference", "reduce"):
            with self.subTest(motion=motion):
                self.page.emulate_media(reduced_motion=motion)
                self.results.get_by_role("button", name="Fissa Drago rosso").click()
                red = self.page.get_by_role("article", name="Drago rosso")
                self.drag(red, "Drago rosso", green)
                expect(red).to_have_count(0)
                expect(self.page.locator(".desk-float")).to_have_count(0)
                expect(self.query).to_be_focused()
                expect(self.page.get_by_role("dialog")).to_have_count(0)

    def test_D24_focus_the_first_card_during_a_keyboard_drop(self):
        self.page.set_viewport_size({"width": 1366, "height": 420})
        self.dragons()
        for color in ("rosso", "verde"):
            self.move_by_key(self.results, "Drago " + color)
        column = self.page.locator(".desk-column").first
        self.results.get_by_role("button", name="Sposta Drago bianco").press("Space")
        # Move focus after layout has settled but before the drop animation ends.
        column.evaluate("""async column => {
            document.activeElement.dispatchEvent(new KeyboardEvent('keydown', {key: 'Enter', bubbles: true}));
            const animations = column.getAnimations({subtree: true});
            for (const animation of animations) animation.pause();
            await new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve)));
            column.querySelector('.desk-grip').focus();
            for (const animation of animations) animation.finish();
        }""")
        expect(column.locator("h2")).to_have_text(["Drago rosso", "Drago verde", "Drago bianco"])
        self.assertGreater(column.evaluate("el => el.scrollHeight - el.clientHeight"), 0)
        first = column.locator(".desk-grip").first
        expect(first).to_be_focused()
        expect(first).to_be_in_viewport()

    def test_C10_close_moves_focus_to_closest_neighbor(self):
        first, middle, last = self.pin_names("Prono", "Attacco", "Vantaggio")
        middle.get_by_role("button", name="Chiudi", exact=True).click()
        expect(last).to_be_focused()
        expect(middle).to_have_count(0)
        last.get_by_role("button", name="Chiudi", exact=True).click()
        expect(first).to_be_focused()
        first.get_by_role("button", name="Chiudi", exact=True).click()
        expect(self.query).to_be_focused()
        expect(self.page.get_by_text("Cerca una voce e fissala qui")).to_be_visible()

    def test_C11_close_cancels_the_entry_and_discards_late_html(self):
        held = []
        self.page.route("**/dashboard/entry?*", lambda r: held.append(r))
        card, = self.pin_names("Prono")
        self.page.evaluate("""() => {
            const read = window.fetch;
            window.fetch = (url, opts) => {
                if (url.startsWith('/dashboard/entry?')) window.entrySignal = opts?.signal;
                return read(url, opts);
            };
        }""")
        with self.page.expect_request("**/dashboard/entry?*"):
            card.locator("h2 a").click()
        self.page.keyboard.press("Escape")
        expect(card.locator("h2 a")).to_be_focused()
        held[0].fulfill(content_type="text/html", body="<p>Risposta tardiva</p>")
        self.assertTrue(self.page.evaluate("window.entrySignal?.aborted"))
        expect(self.page.locator("#desk-reader")).not_to_contain_text("Risposta tardiva")
        expect(card).to_have_count(1)

    def test_C12_cards_fill_each_column_from_top_to_bottom(self):
        self.page.route("**/dashboard/entry?*", lambda r: r.fulfill(content_type="text/html", body=self.entry_html()))
        cards = self.pin_names("Prono", "Vantaggio", "Attacco", "Scudo", "Fuga", "Luce")
        first, second = cards[:2]
        header = self.query.bounding_box()
        deck = self.page.locator(".desk-cards")
        gap, bottom = deck.evaluate("""el => {
            const style = getComputedStyle(el);
            return [parseFloat(style.rowGap),
                    el.getBoundingClientRect().top + el.clientHeight - parseFloat(style.paddingBottom)];
        }""")
        boxes = [card.bounding_box() for card in cards]
        self.assertAlmostEqual(boxes[0]["x"], boxes[1]["x"], delta=1)
        self.assertLessEqual(boxes[0]["y"], 18)
        self.assertGreater(boxes[0]["width"], 420)
        self.assertGreater(boxes[-1]["x"], boxes[0]["x"])
        for last, card in zip(boxes, boxes[1:]):
            next_y = last["y"] + last["height"] + gap
            if next_y + card["height"] <= bottom + 0.5:
                self.assertAlmostEqual(card["x"], last["x"], delta=1)
                self.assertAlmostEqual(card["y"], next_y, delta=1)
            else:
                self.assertGreater(card["x"], last["x"])
                self.assertAlmostEqual(card["y"], boxes[0]["y"], delta=1)
            self.assertLessEqual(card["y"] + card["height"], bottom + 1)

        first.locator("h2 a").click()
        reader = self.page.get_by_role("dialog")
        expect(reader.locator("[data-passage]")).to_be_in_viewport()
        reader.locator(".desk-reader-body").evaluate("el => el.scrollTop = 432")
        self.page.keyboard.press("Escape")
        expect(first.locator("h2 a")).to_be_focused()
        self.assertEqual(self.query.bounding_box(), header)
        self.assertEqual(self.page.evaluate("document.scrollingElement.scrollTop"), 0)
        self.assertEqual(second.bounding_box(), boxes[1])

    def test_C13_extra_columns_scroll_only_inside_the_deck(self):
        first, second, *_, last = self.pin_names(
            "Prono", "Attacco", "Vantaggio", "Scudo", "Fuga", "Luce", "Passo", "Dardo", "Riposo", "Corda"
        )
        row = self.page.locator(".desk-cards")
        expect(last).to_be_focused()
        expect(last).to_be_in_viewport(ratio=0.99)
        self.assertGreater(row.evaluate("el => el.scrollLeft"), 0)
        self.assertTrue(self.page.evaluate("document.documentElement.scrollWidth <= innerWidth && scrollX === 0"))
        self.assertAlmostEqual(first.bounding_box()["width"], second.bounding_box()["width"], delta=1)
        self.assertGreater(second.bounding_box()["width"], 420)
        self.query.fill("pr")
        self.query.press("Shift+Enter")
        expect(first).to_be_focused()
        expect(first).to_be_in_viewport(ratio=0.99)
        self.assertEqual(row.evaluate("el => el.scrollLeft"), 0)

    def test_C14_cards_keep_reading_actions_beside_one_handle(self):
        first, second = self.pin_names("Prono", "Attacco")
        for card in (first, second):
            buttons = card.get_by_role("button")
            self.assertEqual(buttons.evaluate_all(
                "els => els.map(el => el.getAttribute('aria-label') || el.textContent.trim())"
            ), ["Sposta " + card.get_attribute("aria-label"), "Chiudi", "Metti da parte"])
            expect(card.locator("h2 a")).to_be_visible()
        self.query.press("ArrowDown")
        expect(self.results.get_by_role("link").first).to_be_focused()
        self.page.keyboard.press("ArrowUp")
        expect(self.query).to_be_focused()
        expect(self.page.locator(".desk-card h2")).to_have_text(["Prono", "Attacco"])

    def test_wheel_over_a_pin_reaches_automatic_and_arranged_columns(self):
        self.page.set_viewport_size({"width": 1024, "height": 600})
        first, *_ = self.pin_names("Prono", "Attacco", "Vantaggio", "Scudo", "Fuga")
        for arranged in (False, True):
            with self.subTest(arranged=arranged):
                if arranged:
                    self.move_by_key(first, "Prono", "ArrowDown")
                first.locator(".desk-card-compact").hover()
                deck = self.page.locator(".desk-cards")
                self.assertEqual(deck.evaluate("el => el.scrollLeft"), 0)
                self.page.mouse.wheel(250, 0)
                expect(deck).not_to_have_js_property("scrollLeft", 0)
                self.assertEqual(self.page.evaluate("scrollX"), 0)

    def test_wheel_over_a_passage_scrolls_its_column(self):
        self.page.set_viewport_size({"width": 1024, "height": 500})
        names = ("Prono", "Attacco", "Vantaggio", "Scudo")
        self.page.route("**/dashboard/passages?*", lambda r: r.fulfill(json={"items": [{
            "href": "/catalog/rules/5.5e/prono", "at": "p1", "heading": "Movimento",
            "before": "Una creatura " * 6, "match": "prona", "after": " può strisciare" * 18,
        }]}))
        self.lookup(*({"name": name, "kind": "Glossario", "href": "/catalog/rules/5.5e/" + name.lower()}
                      for name in names))
        self.query.fill("prona")
        expect(self.results.locator("mark")).to_have_text("prona")
        self.move_by_key(self.results, "Prono")
        for name in names[1:]:
            self.query.fill(name[:2].lower())
            self.move_by_key(self.results, name)
        column = self.page.locator(".desk-column").first
        column.evaluate("el => el.scrollTop = 0")
        column.locator("mark").hover()
        self.page.mouse.wheel(0, 200)
        expect(column).not_to_have_js_property("scrollTop", 0)
        self.assertEqual(self.page.evaluate("scrollY"), 0)

    def test_long_pinned_passage_stays_compact_with_the_match_visible(self):
        self.page.route("**/dashboard/preview?*", lambda r: r.fulfill(json={
            "kind": "Mostro", "facts": "CA 15 · PF 7", "at": "p1", "heading": "Azioni bonus",
            "before": "Il goblin " * 8, "match": "Fuga agile", "after": " si nasconde" * 22,
        }))
        self.restore_pins({"href": "/catalog/monsters/5e/goblin", "title": "Goblin", "edition": "5e", "at": "p1"})
        card = self.page.locator(".desk-card")
        expect(card.locator("mark")).to_have_text("Fuga agile")
        expect(card.locator(".desk-excerpt")).to_contain_text("…")
        for width, height in ((1366, 768), (360, 640)):
            self.page.set_viewport_size({"width": width, "height": height})
            expect(card.locator("mark")).to_be_in_viewport(ratio=0.99)
            expect(card.locator(".desk-stash")).to_be_in_viewport()
            body = card.locator(".desk-card-compact")
            self.assertEqual(body.evaluate("el => { el.scrollTop = 100; return el.scrollTop }"), 0)

    def test_long_casting_time_leaves_room_for_the_pinned_match(self):
        href = "/catalog/spells/5.5e/counterspell"
        facts = ("3° livello · 18 metri · reazione, che l'incantatore può effettuare quando vede una creatura "
                 "entro 18 metri da lui lanciare un incantesimo con componenti verbali, somatiche o materiali")
        phrase = "dissolve senza alcun effetto"
        self.page.route("**/dashboard/passages?*", lambda r: r.fulfill(json={"items": [{
            "href": href, "at": "p1", "heading": "Descrizione", "match": phrase,
            "before": "su Costituzione. Se lo fallisce, l'incantesimo si ",
            "after": " e l'azione, azione bonus o reazione utilizzata per lanciarlo viene sprecata.",
        }]}))
        self.lookup({"name": "Controincantesimo", "kind": "Incantesimo", "href": href, "facts": facts})
        self.query.fill(phrase)
        expect(self.results.locator("mark")).to_have_text(phrase)
        self.query.press("Shift+Enter")
        card = self.page.locator(".desk-card")
        for width, height in ((360, 640), (320, 568), (844, 390)):
            with self.subTest(width=width):
                self.page.set_viewport_size({"width": width, "height": height})
                expect(card.locator(".desk-card-facts")).to_be_in_viewport()
                expect(card.locator("mark")).to_be_in_viewport(ratio=0.99)
                expect(card.locator(".desk-excerpt")).to_be_in_viewport(ratio=0.99)
                expect(card.locator(".desk-stash")).to_be_in_viewport(ratio=0.99)

    def test_C15_card_link_returns_without_moving_the_card(self):
        ref = "/catalog/rules/5.5e/attacco"
        html = self.entry_html(f'<a href="{ref}">Attacco</a>')
        self.page.route("**/dashboard/entry?*", lambda r: r.fulfill(content_type="text/html", body=html))
        first, second = self.pin_names("Prono", "Attacco")
        before = second.bounding_box()
        first.locator("h2 a").click()
        link = self.page.get_by_role("dialog").get_by_role("link", name="Attacco")
        expect(link).to_be_in_viewport()
        body = self.page.locator(".desk-reader-body")
        top = body.evaluate("el => el.scrollTop")
        self.assertGreater(top, 0)
        link.press("Enter")
        expect(self.page).to_have_url(self.base + ref)
        expect(link).to_be_visible()
        self.page.go_back()
        expect(self.page).to_have_url(self.base + "/catalog/rules/5.5e/prono")
        expect(body).to_have_js_property("scrollTop", top)
        self.page.keyboard.press("Escape")
        expect(first.locator("h2 a")).to_be_focused()
        self.assertEqual(second.bounding_box(), before)

    def drawer(self):
        return self.page.locator(".desk-drawer")

    def test_W01_stash_drops_the_entry_and_opens_without_detail_fetches(self):
        requests = []

        def entry(route):
            requests.append(route.request.url)
            route.fulfill(content_type="text/html", body=self.entry_html())

        self.page.route("**/dashboard/entry?*", entry)
        card = self.goblin_passage()
        card.locator("h2 a").click()
        expect(self.page.locator("#desk-reader [data-passage]")).to_be_in_viewport()
        self.page.keyboard.press("Escape")
        card.get_by_role("button", name="Metti da parte").click()
        expect(card).to_have_count(0)
        expect(self.page.get_by_text("Dettaglio completo")).to_have_count(0)
        drawer = self.drawer()
        expect(drawer.locator("summary")).to_contain_text("Cassetto (1)")
        drawer.locator("summary").click()
        item = drawer.get_by_role("listitem")
        expect(item).to_contain_text("Goblin guerriero")
        expect(item).to_contain_text("2024")
        self.assertEqual(len(requests), 1)

    def test_W02_restore_the_passage_from_the_drawer(self):
        card = self.goblin_passage()
        card.get_by_role("button", name="Metti da parte").click()
        self.drawer().locator("summary").click()
        self.drawer().get_by_role("button", name="Ripristina Goblin guerriero").click()
        expect(card).to_be_focused()
        expect(card.locator("mark")).to_have_text("Fuga agile")
        expect(card.locator("h2 a")).to_have_attribute("data-at", "bonus/1")

    def test_W03_repin_takes_a_reference_out_of_the_drawer(self):
        card = self.goblin_passage()
        card.get_by_role("button", name="Metti da parte").click()
        self.query.fill("go")
        self.query.press("Shift+Enter")
        expect(card).to_be_focused()
        expect(card.locator("mark")).to_have_text("Fuga agile")
        expect(self.drawer().locator("summary")).to_contain_text("Cassetto (0)")
        expect(self.drawer().get_by_role("listitem")).to_have_count(0)

    def test_W04_only_close_the_selected_drawer_item(self):
        for card in self.pin_names("Prono", "Attacco", "Vantaggio"):
            card.get_by_role("button", name="Metti da parte").click()
        drawer = self.drawer()
        drawer.locator("summary").click()
        drawer.get_by_role("button", name="Chiudi Attacco").click()
        expect(drawer.get_by_role("listitem")).to_have_count(2)
        expect(drawer.get_by_role("listitem").first).to_contain_text("Prono")
        expect(drawer.get_by_role("listitem").last).to_contain_text("Vantaggio")
        expect(drawer.get_by_role("button", name="Ripristina Vantaggio")).to_be_focused()

    def persistent_page(self, profile):
        context = self.browser.browser_type.launch_persistent_context(profile, viewport={"width": 1366, "height": 768})
        self.addCleanup(context.close)
        self.page = context.pages[0]
        self.page.set_default_timeout(5000)
        self.page.route("https://fonts.**", lambda r: r.abort())
        self.query = self.page.locator("#landing-search-query")
        self.results = self.page.locator("#landing-search-results")
        return context

    def test_W05_ordered_lists_survive_a_browser_restart(self):
        profile = tempfile.TemporaryDirectory()
        self.addCleanup(profile.cleanup)
        context = self.persistent_page(profile.name)
        first, second, third, fourth = self.pin_names("Prono", "Attacco", "Vantaggio", "Concentrazione")
        fourth.get_by_role("button", name="Metti da parte").click()
        first.get_by_role("button", name="Metti da parte").click()
        second.get_by_role("button", name="Metti da parte").click()
        self.drawer().locator("summary").click()
        self.drawer().get_by_role("button", name="Ripristina Attacco").click()
        self.drawer().locator("summary").click()
        self.page.route("**/dashboard/entry?*", lambda r: r.fulfill(content_type="text/html", body=self.entry_html()))
        third.locator("h2 a").click()
        expect(self.page.locator("#desk-reader [data-passage]")).to_be_in_viewport()
        self.page.keyboard.press("Escape")
        self.page.locator("#landing-search-edition").select_option("5e")
        self.ready()
        context.close()

        self.persistent_page(profile.name)
        self.catalog()
        self.home()
        self.ready()
        expect(self.page.locator("#landing-search-edition")).to_have_value("5e")
        expect(self.page.locator(".desk-card h2")).to_have_text(["Vantaggio", "Attacco"])
        self.assertEqual([meta[-4:] for meta in self.page.locator(".desk-card small").all_inner_texts()], ["2024", "2024"])
        expect(self.page.get_by_role("button", name="Espandi", exact=True)).to_have_count(0)
        drawer = self.drawer()
        expect(drawer.locator("summary")).to_contain_text("Cassetto (2)")
        expect(drawer.locator("ul")).to_be_hidden()
        drawer.locator("summary").click()
        expect(drawer.locator("li span")).to_have_text(["Concentrazione · 2024", "Prono · 2024"])

    def restore_pins(self, *rows, drawer=()):
        self.page.route(self.base + "/seed", lambda r: r.fulfill(content_type="text/html", body="<title>Setup</title>"))
        self.page.goto(self.base + "/seed")
        self.page.evaluate("saved => localStorage.setItem('desk.workspace', JSON.stringify(saved))",
                           {"version": 1, "row": list(rows), "drawer": list(drawer)})
        calls = self.catalog()
        self.home("?edition=5.5e")
        self.ready()
        return calls

    def test_migrate_saved_srd_references(self):
        old = "/srd/glossario/5.5e/concentrazione"
        current = "/catalog/rules/5.5e/glossary-concentration"
        goblin = "/catalog/monsters/5e/goblin"
        previews = []
        def preview(route):
            previews.append(route.request.url)
            route.fulfill(json={"available": True, "kind": "Glossario", "facts": "Regola"})
        self.page.route("**/dashboard/preview?*", preview)
        self.restore_pins({"href": old, "title": "Concentrazione", "edition": "5.5e"},
                          {"href": goblin, "title": "Goblin", "edition": "5e"},
                          drawer=[{"href": current, "title": "Doppione", "edition": "5.5e"},
                                  {"href": "/srd/classi/5e/mago", "title": "Mago", "edition": "5e"}])
        expect(self.page.locator(".desk-card h2 a").first).to_have_attribute("href", current)
        expect(self.page.locator(".desk-card h2")).to_have_text(["Concentrazione", "Goblin"])
        expect(self.drawer().locator("summary")).to_contain_text("Cassetto (1)")
        saved = self.page.evaluate("JSON.parse(localStorage.getItem('desk.workspace'))")
        self.assertEqual([r["href"] for r in saved["row"]], [current, goblin])
        self.assertEqual([r["href"] for r in saved["drawer"]], ["/catalog/classes/5e/wizard"])
        self.assertFalse(any("%2Fsrd" in url for url in previews))
        self.page.route("**/dashboard/redirects", lambda _: self.fail("Already migrated"))
        self.page.reload()
        expect(self.page.locator(".desk-card h2")).to_have_text(["Concentrazione", "Goblin"])

    def test_failed_pin_migration_does_not_replace_saved_references(self):
        old = {"href": "/srd/classi/5e/mago", "title": "Mago", "edition": "5e"}
        self.page.route("**/dashboard/redirects", lambda r: r.fulfill(status=503))
        self.restore_pins(old)
        expect(self.page.locator("#desk-unsaved")).to_be_visible()
        saved = self.page.evaluate("JSON.parse(localStorage.getItem('desk.workspace'))")
        self.assertEqual(saved["row"], [old])

    def test_W06_refresh_only_visible_pins_from_their_original_edition(self):
        requests = []
        old = "/catalog/monsters/5e/goblin"

        def preview(route):
            requests.append(route.request.url)
            route.fulfill(json={"href": old, "name": "Goblin", "kind": "Mostro", "facts": "CA 15 · PF 7",
                                "match": "Fuga agile", "after": " · testo del 2014", "at": "traits/1", "available": True})

        self.page.route("**/dashboard/preview?*", preview)
        self.page.route("**/dashboard/entry?*", lambda _: self.fail("Restoring opened a full entry"))
        calls = self.restore_pins({"href": old, "title": "Goblin", "edition": "5e", "at": "traits/1"},
                                 drawer=[{"href": "/catalog/conditions/5.5e/prone", "title": "Prono", "edition": "5.5e"}])
        card = self.page.get_by_role("article", name="Goblin")
        expect(card).to_contain_text("Mostro · 2014")
        expect(card).to_contain_text("CA 15 · PF 7")
        expect(card).to_contain_text("Fuga agile · testo del 2014")
        self.assertEqual(len(requests), 1)
        self.assertIn("ref=%2Fcatalog%2Fmonsters%2F5e%2Fgoblin", requests[0])
        self.assertIn("at=traits%2F1", requests[0])
        self.assertEqual(calls, ["edition=5.5e"])

    def test_W07_stale_locator_keeps_original_page(self):
        href = "/catalog/monsters/5.5e/goblin-warrior"
        self.page.route("**/dashboard/preview?*", lambda r: r.fulfill(json={
            "href": href, "at": "stale", "available": False, "before": "Una voce diversa"}))
        self.restore_pins({"href": href, "title": "Goblin guerriero", "edition": "5.5e", "at": "stale"})
        card = self.page.get_by_role("article", name="Goblin guerriero")
        expect(card).to_contain_text("Passaggio non più disponibile")
        expect(card).not_to_contain_text("Una voce diversa")
        expect(card.locator("h2 a")).to_have_attribute("href", href)

    def test_restored_definition_fits_above_the_card_actions(self):
        # Pins saved from the old preview can have the entire opening as their match.
        definition = "Quando il personaggio è prono, può strisciare o rialzarsi. " * 5
        self.page.route("**/dashboard/preview?*", lambda r: r.fulfill(json={
            "kind": "Condizione", "heading": "Descrizione", "match": definition, "at": "opening",
        }))
        self.page.route("**/dashboard/entry?*", lambda r: r.fulfill(
            content_type="text/html", body=self.entry_html(definition)))
        self.page.set_viewport_size({"width": 320, "height": 568})
        self.restore_pins({"href": "/catalog/conditions/5.5e/prone", "title": "Prono",
                           "edition": "5.5e", "at": "opening"})
        card = self.page.locator(".desk-card")
        expect(card.locator("mark")).to_have_text(definition)
        expect(card.locator(".desk-excerpt")).to_be_in_viewport(ratio=0.99)
        with self.page.expect_request("**/dashboard/entry?*at=opening"):
            card.locator("h2 a").click()
        expect(self.page.locator("#desk-reader [data-passage]")).to_have_text(definition)

    def test_expired_passage_still_opens_while_the_pin_is_loading(self):
        path = "/catalog/rules/5.5e/combat"
        requests, preview = [], []

        def entry(route):
            requests.append(route.request.url)
            if "at=" in route.request.url:
                return route.fulfill(status=410, json={"available": False})
            route.fulfill(content_type="text/html", body="<article><h1>Combattimento</h1></article>")

        self.page.route("**/dashboard/entry?*", entry)
        self.page.route("**/dashboard/preview?*", lambda r: preview.append(r))
        self.restore_pins({"href": path, "title": "Combattimento", "edition": "5.5e", "at": "expired"})
        self.page.locator(".desk-card h2 a").click()
        reader = self.page.get_by_role("dialog")
        expect(reader.locator("h1")).to_have_text("Combattimento")
        expect(reader.get_by_role("status")).to_contain_text("Passaggio non più disponibile")
        self.assertEqual(len(requests), 2)
        self.assertNotIn("at=", requests[-1])
        self.assertFalse(self.page.evaluate("!!history.state.reader.at"))
        self.page.keyboard.press("Escape")
        preview[0].fulfill(status=410, json={"available": False})
        expect(self.page.locator(".desk-card")).to_contain_text("Passaggio non più disponibile")

    def test_W08_one_failed_restore_retains_its_slot_and_can_retry(self):
        tries = []

        def preview(route):
            if "attacco" in route.request.url:
                tries.append(route.request.url)
                if len(tries) == 1:
                    route.fulfill(status=503)
                    return
            route.fulfill(json={"available": True, "kind": "Glossario", "facts": "Regola di gioco"})

        self.page.route("**/dashboard/preview?*", preview)
        names = ["Prono", "Attacco", "Vantaggio"]
        self.restore_pins(*({"href": "/catalog/rules/5.5e/" + title.lower(), "title": title, "edition": "5.5e"}
                            for title in names))
        cards = self.page.get_by_role("article")
        expect(cards.first).to_contain_text("Regola di gioco")
        expect(cards.last).to_contain_text("Regola di gioco")
        expect(self.page.locator(".desk-card h2")).to_have_text(names)
        expect(cards.nth(1).get_by_role("button", name="Chiudi", exact=True)).to_be_visible()
        cards.nth(1).get_by_role("button", name="Riprova").click()
        expect(cards.nth(1)).to_contain_text("Regola di gioco")
        expect(self.page.locator(".desk-card h2")).to_have_text(names)
        self.assertEqual(len(tries), 2)

    def test_W09_only_query_and_edition_travel_in_the_url(self):
        card, = self.pin_names("Prono")
        expect(card).to_be_focused()
        self.query.fill("prono")
        url = self.page.url
        self.assertEqual(url, self.base + "/?edition=5.5e&q=prono")
        context = self.browser.new_context()
        self.addCleanup(context.close)
        other = context.new_page()
        other.route("https://fonts.**", lambda r: r.abort())
        other.route("**/dashboard/names?*", lambda r: r.fulfill(json={"revision": "new", "items": [
            {"name": "Prono", "href": "/catalog/conditions/5.5e/prone", "kind": "Glossario"}]}))
        other.goto(url, wait_until="domcontentloaded")
        expect(other.locator("#landing-search-query")).to_have_value("prono")
        expect(other.locator("#landing-search-results strong")).to_have_text("Prono")
        expect(other.get_by_role("article")).to_have_count(0)
        expect(other.locator(".desk-drawer summary")).to_contain_text("Cassetto (0)")

    def test_W10_local_storage_has_only_identity_title_and_locator(self):
        self.page.route("**/dashboard/entry?*", lambda r: r.fulfill(content_type="text/html", body=self.entry_html()))
        card = self.goblin_passage()
        card.locator("h2 a").click()
        expect(self.page.locator("#desk-reader [data-passage]")).to_be_in_viewport()
        self.page.keyboard.press("Escape")
        self.query.fill("una ricerca privata")
        saved = self.page.evaluate("""() => Object.fromEntries(Object.keys(localStorage)
            .filter(key => key.startsWith('desk.')).map(key => [key, localStorage.getItem(key)]))""")
        self.assertEqual(set(saved), {"desk.edition", "desk.workspace"})
        self.assertEqual(saved["desk.edition"], "5.5e")
        self.assertEqual(self.page.evaluate("JSON.parse(localStorage.getItem('desk.workspace'))"), {
            "version": 2, "row": [{"href": "/catalog/monsters/5.5e/goblin-warrior", "edition": "5.5e",
                                    "title": "Goblin guerriero", "at": "bonus/1"}], "drawer": []})

    def test_W11_storage_blocked_does_not_prevent_pinning(self):
        self.page.add_init_script("""Object.defineProperty(window, 'localStorage', {
            get() { throw new DOMException('Storage blocked', 'SecurityError'); }
        });""")
        card, = self.pin_names("Prono")
        expect(card).to_be_focused()
        expect(self.page.get_by_text("Le modifiche non verranno salvate", exact=False)).to_be_visible()
        card.get_by_role("button", name="Metti da parte").click()
        expect(self.drawer().locator("summary")).to_contain_text("Cassetto (1)")

    def test_W12_back_from_a_pinned_page_preserves_both_lists(self):
        self.page.route("**/dashboard/entry?*", lambda r: r.fulfill(content_type="text/html", body=self.entry_html("Prono")))
        self.page.route("**/dashboard/preview?*", lambda r: r.fulfill(json={"kind": "Glossario", "available": True}))
        first, second, third = self.pin_names("Prono", "Attacco", "Vantaggio")
        second.get_by_role("button", name="Metti da parte").click()
        first.locator("h2 a").click()
        expect(self.page).to_have_url(self.base + "/catalog/rules/5.5e/prono")
        self.page.go_back(wait_until="domcontentloaded")
        self.ready()
        expect(self.query).to_have_value("va")
        expect(self.page.locator(".desk-card h2")).to_have_text(["Prono", "Vantaggio"])
        self.drawer().locator("summary").click()
        expect(self.drawer().locator("li span")).to_have_text(["Attacco · 2024"])

    def touch_page(self):
        page = self.browser.new_page(viewport={"width": 390, "height": 844}, is_mobile=True, has_touch=True)
        self.addCleanup(page.close)
        page.route("https://fonts.**", lambda r: r.abort())
        self.page, self.query = page, page.locator("#landing-search-query")

    def test_M01_touch_opens_the_reader_directly(self):
        self.touch_page()
        self.page.route("**/dashboard/entry?*", lambda r: r.fulfill(
            content_type="text/html", body="<article><h1>Prono</h1><p>Una condizione.</p></article>"))
        self.lookup({"name": "Prono", "kind": "Glossario", "href": "/catalog/conditions/5.5e/prone"})
        self.query.fill("pr")
        before = self.page.url
        pin = self.results.get_by_role("button", name="Fissa Prono")
        expect(pin).to_have_css("width", "44px")
        expect(pin).to_have_css("height", "44px")
        expect(self.results.get_by_role("button", name="Anteprima di Prono")).to_have_count(0)
        self.results.get_by_role("link").tap()
        reader = self.page.get_by_role("dialog")
        expect(reader).to_contain_text("Una condizione.")
        expect(self.page.locator(".desk-preview")).to_have_count(0)
        reader.get_by_label("Chiudi dettaglio").tap()
        expect(self.page).to_have_url(before)
        pin.tap()
        expect(self.page.get_by_role("article", name="Prono")).to_be_in_viewport()

    def test_M02_switch_one_mobile_card_at_a_time(self):
        first, second, third = self.pin_names("Prono", "Attacco", "Vantaggio")
        self.page.set_viewport_size({"width": 390, "height": 844})
        switcher = self.page.get_by_role("group", name="Cambia scheda")
        expect(switcher).to_be_in_viewport()
        expect(third).to_be_in_viewport(ratio=0.99)
        expect(second).not_to_be_in_viewport()
        switcher.get_by_role("button", name="Scheda precedente").click()
        expect(second).to_be_in_viewport(ratio=0.99)
        expect(first).not_to_be_in_viewport()
        expect(third).not_to_be_in_viewport()
        switcher.get_by_role("button", name="Scheda precedente").click()
        expect(first).to_be_in_viewport(ratio=0.99)
        switcher.get_by_role("button", name="Scheda successiva").click()
        expect(second).to_be_in_viewport(ratio=0.99)
        expect(self.query).to_be_in_viewport()
        expect(self.drawer().locator("summary")).to_be_in_viewport()
        self.assertTrue(self.page.evaluate("document.documentElement.scrollWidth <= innerWidth"))

    def test_M03_resize_keeps_the_reader_and_both_cards(self):
        self.page.route("**/dashboard/entry?*", lambda r: r.fulfill(content_type="text/html", body=self.entry_html()))
        first, second = self.pin_names("Prono", "Vantaggio")
        second.locator("h2 a").click()
        reader = self.page.get_by_role("dialog")
        expect(reader.locator("[data-passage]")).to_be_in_viewport()
        self.page.set_viewport_size({"width": 390, "height": 844})
        expect(reader).to_have_css("width", "390px")
        expect(reader).to_have_css("height", "844px")
        reader.get_by_label("Chiudi dettaglio").click()
        expect(second.locator("h2 a")).to_be_focused()
        self.page.set_viewport_size({"width": 1366, "height": 768})
        expect(self.page.locator(".desk-card h2")).to_have_text(["Prono", "Vantaggio"])
        for card in (first, second):
            expect(card).to_be_in_viewport(ratio=0.99)

    @unittest.skipUnless(os.getenv("BASE_URL"), "requires both imported editions")
    def test_reach_third_result_with_only_the_results_rail(self):
        for width, height in ((1280, 800), (402, 874)):
            with self.subTest(width=width):
                if width == 402:
                    self.touch_page()
                self.page.set_viewport_size({"width": width, "height": height})
                self.home()
                self.ready()
                self.query.fill("fuoco")
                # A locator click could scroll a clipping ancestor for us.
                result = self.page.locator("#landing-search-results a").nth(2)
                self.assertTrue(result.evaluate("""link => {
                    const rail = link.closest('.desk-rail');
                    const offset = link.getBoundingClientRect().top - rail.getBoundingClientRect().top;
                    rail.scrollBy({top: offset - rail.clientHeight / 2, behavior: 'instant'});
                    const box = link.getBoundingClientRect();
                    const target = document.elementFromPoint(box.left + box.width / 2, box.top + box.height / 2);
                    return link.contains(target);
                }"""))

    def test_M04_scrolled_result_tap_hits_the_link(self):
        self.touch_page()
        self.lookup(*({"name": f"Prono {i:02}", "kind": "Voce", "href": f"/catalog/rules/5.5e/{i}"}
                      for i in range(35)))
        self.query.fill("pr")

        def verify_center(index):
            link = self.results.get_by_role("link").nth(index)
            link.scroll_into_view_if_needed()
            self.assertTrue(link.evaluate("""link => {
                const b = link.getBoundingClientRect();
                return document.elementFromPoint(b.x + b.width / 2, b.y + b.height / 2)?.closest('a') === link;
            }"""))

        verify_center(16)
        self.results.get_by_role("button", name="Altri risultati").tap()
        verify_center(29)
        path = "/catalog/rules/5.5e/29"
        self.page.route(self.base + path, lambda r: r.fulfill(body="Una voce"))
        self.results.get_by_role("link").nth(29).tap()
        expect(self.page).to_have_url(self.base + path)

    def test_X02_more_names_precede_passage_only_hits(self):
        path = "/catalog/rules/5.5e/combat"
        self.page.route("**/dashboard/passages?*", lambda r: r.fulfill(json={"items": [
            {"href": path, "before": "Essere ", "match": "prono", "at": "effects"},
        ]}))
        self.lookup(*({"name": f"Prono {i:02}", "kind": "Voce", "href": f"/catalog/rules/5.5e/{i}"}
                      for i in range(21)), {"name": "Combattimento", "kind": "Regola", "href": path})
        self.query.fill("prono")
        expect(self.results.locator("mark")).to_have_text("prono")
        self.results.get_by_role("button", name="Altri risultati").click()
        links = self.results.get_by_role("link")
        expect(links.nth(20)).to_be_focused()
        expect(links.nth(20)).to_contain_text("Prono 20")
        expect(links.nth(21)).to_contain_text("Combattimento")

    def test_X01_cache_bust_card_script_with_its_content(self):
        self.catalog()
        self.home()
        self.ready()
        script = self.page.locator('script[src*="/js/dashboard-cards."]')
        self.assertRegex(script.get_attribute("src"), r"^/static/js/dashboard-cards\.[0-9a-f]{16}\.js$")

    def test_X03_browsing_results_leaves_the_pinned_turn_visible(self):
        card = self.goblin_passage()
        self.query.fill("prono")
        self.query.press("ArrowDown")
        expect(self.results.get_by_role("link")).to_be_focused()
        for part in (card.locator("h2"), card.locator(".desk-card-facts"), card.locator("mark")):
            self.assertTrue(part.evaluate("""el => {
                const b = el.getBoundingClientRect();
                return el.contains(document.elementFromPoint(b.x + b.width / 2, b.y + b.height / 2));
            }"""))
        expect(card.locator("mark")).to_be_in_viewport()

    def test_X04_ordinary_routes_never_request_the_dashboard(self):
        requests = []
        self.page.on("request", lambda r: requests.append(r.url) if "/dashboard/" in r.url or
                     "/static/js/dashboard" in r.url else None)
        for path in ("/giocare", "/preparare", "/combattimenti",
                     "/mappe", "/generatori"):
            response = self.page.goto(self.base + path, wait_until="domcontentloaded", timeout=15000)
            self.assertTrue(response.ok, (path, response.status))
            expect(self.page.locator(".desk")).to_have_count(0)
        self.assertEqual(requests, [])

    def test_dashboard_bundle_only_has_current_search_and_reader(self):
        self.home()
        css = self.page.locator('link[rel="stylesheet"][href^="/static/"]').first
        bundle = self.page.request.get(self.base + css.get_attribute("href")).text()
        self.assertIn(".desk-result", bundle)
        self.assertIn(".desk-reader-body", bundle)
        for selector in (".collection-grid", ".search-dropdown", ".filter-overlay", ".stat-block",
                         ".version-switcher", ".desk-preview", ".desk-inspect"):
            self.assertNotIn(selector, bundle, selector)

    def test_retired_srd_lists_redirect_to_dashboard_search(self):
        for path, target in [
            ("/srd", "/"),
            ("/srd/mostri?_source_short=5e&q=goblin", "/?edition=5e&q=goblin"),
            ("/srd/search?q=concentrazione", "/?q=concentrazione"),
            ("/srd/area/personaggi", "/"),
            ("/srd/glossario/5.5e/concentrazione", "/catalog/rules/5.5e/glossary-concentration"),
        ]:
            with self.subTest(path=path):
                response = self.page.request.get(self.base + path, max_redirects=0)
                self.assertEqual(response.status, 301)
                self.assertEqual(response.headers["location"], target)
        self.assertNotIn(".online/srd", self.page.request.get(self.base + "/sitemap.xml").text())

    def test_X05_link_in_older_edition_pin_keeps_that_edition(self):
        old = "/catalog/conditions/5e/prone"
        self.page.route("**/dashboard/names?*", lambda r: r.fulfill(json={"revision": "two", "items": [
            {"name": "Goblin", "kind": "Mostro", "href": "/catalog/monsters/5e/goblin"}
        ] if r.request.url.endswith("=5e") else []}))
        self.page.route("**/dashboard/entry?*", lambda r: r.fulfill(
            content_type="text/html", body=f'<p><a href="{old}">Prono</a></p>'))
        self.page.route("**/dashboard/preview?*", lambda r: r.fulfill(json={
            "href": old, "name": "Prono", "kind": "Condizione", "facts": "Movimento limitato",
            "before": "Una condizione della vecchia edizione.", "at": "p1"}))
        self.home("?edition=5e")
        self.ready()
        self.query.fill("go")
        self.query.press("Shift+Enter")
        self.page.locator("#landing-search-edition").select_option("5.5e")
        self.ready()
        card = self.page.get_by_role("article", name="Goblin")
        card.locator("h2 a").click()
        self.page.get_by_role("dialog").get_by_role("link", name="Prono").focus()
        self.page.keyboard.press("Shift+Enter")
        self.page.keyboard.press("Escape")
        pinned = self.page.get_by_role("article", name="Prono")
        expect(pinned).to_contain_text("Condizione · 2014")
        expect(pinned).to_contain_text("Movimento limitato")
        expect(pinned.locator("h2 a")).to_have_attribute("href", old)

    def test_X06_keyboard_navigation_skips_preview_controls(self):
        self.lookup({"name": "Prono", "kind": "Condizione", "href": "/catalog/conditions/5.5e/prone"})
        expect(self.page.locator(".desk-hints")).to_contain_text("Seleziona")
        self.query.fill("pr")
        self.query.press("ArrowDown")
        result = self.results.get_by_role("link")
        expect(result).to_be_focused()
        self.page.keyboard.press("Tab")
        expect(self.results.get_by_role("button", name="Fissa Prono")).to_be_focused()
        self.page.keyboard.press("Shift+Tab")
        expect(result).to_be_focused()
        self.page.keyboard.press("Shift+Enter")
        expect(self.page.get_by_role("article", name="Prono")).to_be_focused()

    @unittest.skipUnless(os.getenv("BASE_URL"), "requires both imported editions")
    def test_V04_answers_fit_on_desktop(self):
        for path, label, answer in (
            ("/catalog/spells/5.5e/fireball", "Riuscito", "Metà dei danni"),
            ("/catalog/monsters/5.5e/goblin-warrior", "Azione bonus", "Fuga agile"),
        ):
            with self.subTest(path=path):
                self.page.goto(self.base + path, wait_until="domcontentloaded")
                self.page.evaluate("document.fonts.ready")
                article = self.page.locator("article[data-catalog-resource]")
                group = article.get_by_text(label, exact=True).first.locator("..")
                expect(group).to_contain_text(answer)
                if answer == "Fuga agile":
                    expect(group).to_contain_text("Disimpegno o Nascondersi")
                    expect(article.get_by_role("link", name="Scimitarra")).to_be_in_viewport(ratio=1)
                expect(group).to_be_in_viewport(ratio=1)
                self.assertEqual(self.page.evaluate("scrollY"), 0)

    def test_X09_no_matching_name_is_clear_while_the_server_is_busy(self):
        requests = []
        self.page.route("**/dashboard/passages?*", lambda route: requests.append(route))
        self.lookup()
        self.query.fill("zzzzz")
        status = self.results.get_by_role("status")
        expect(status).to_contain_text("Nessun nome corrispondente")
        expect(status).to_contain_text("Cerco anche nel testo…")
        requests[0].fulfill(json={"items": []})
        expect(status).to_have_text("Nessun risultato")

    @unittest.skipUnless(os.getenv("BASE_URL"), "requires both imported editions")
    def test_V01_name_latency_at_the_table(self):
        from dashboard_metrics import measure_names

        for edition in ("5e", "5.5e"):
            for hold_ms in (0, 2000):
                with self.subTest(edition=edition, hold_ms=hold_ms):
                    report = measure_names(self.browser, self.base, edition, hold_ms)
                    self.assertLess(report["p95_ms"], 200, report)

    @unittest.skipUnless(os.getenv("BASE_URL"), "requires both imported editions")
    def test_V02_report_cold_and_network_dependent_waits(self):
        from dashboard_metrics import measure_waits

        waits = measure_waits(self.browser, self.base, hold_ms=500)
        self.assertEqual(set(waits), {"cold_names_ms", "passage_ms", "first_reader_ms"})
        for point, elapsed in waits.items():
            with self.subTest(point=point):
                self.assertGreaterEqual(elapsed, 500)

    @unittest.skipUnless(os.getenv("BASE_URL"), "requires both imported editions")
    def test_V03_release_unused_lists_results_and_cards(self):
        from dashboard_memory import measure_lifetimes

        self.page.close()
        checkpoints = measure_lifetimes(self.browser, self.base)
        self.assertEqual(checkpoints["list held"]["lists"], [])
        self.assertEqual(checkpoints["10 pinned"]["cards"], 10)
        for label, sample in checkpoints.items():
            with self.subTest(stage=label):
                self.assertEqual(sample["lists"], [sample["edition"]] if label != "list held" else [])
                self.assertEqual(sample["cards"], 10 if label == "10 pinned" else 0)
                self.assertEqual(sample["responses"], 0)
                self.assertEqual(sample["detached"], 0)

    @unittest.skipUnless(os.getenv("BASE_URL"), "requires both imported editions")
    def test_X10_stale_pin_on_the_live_preview_endpoint(self):
        path = "/catalog/monsters/5.5e/goblin-warrior"
        self.restore_pins({"href": path, "title": "Goblin guerriero", "edition": "5.5e", "at": "expired"})
        card = self.page.get_by_role("article", name="Goblin guerriero")
        expect(card).to_contain_text("Passaggio non più disponibile")
        expect(card.locator("h2 a")).to_have_attribute("href", path)
        expect(card.get_by_role("button", name="Espandi")).not_to_be_visible()
        expect(card.get_by_role("button", name="Riprova")).to_have_count(0)

    @unittest.skipUnless(os.getenv("BASE_URL"), "requires both imported editions")
    def test_V05_narrow_reader_keeps_the_answer_first(self):
        self.page.set_viewport_size({"width": 390, "height": 844})
        self.page.set_default_timeout(15_000)
        for path, order in (
            ("/catalog/spells/5.5e/fireball", ("Fallito", "8d6", "Riuscito", "Metà dei danni", "Tempo di lancio")),
            ("/catalog/monsters/5.5e/goblin-warrior", ("CA", "PF", "Nel suo turno", "Azione bonus", "Fuga agile", "Furtività")),
            ("/catalog/conditions/5.5e/prone", ("Movimento limitato", "rialzarsi")),
            ("/srd/glossario/5.5e/concentrazione", ("Per rimanere attivi", "metà dei danni subiti")),
            ("/catalog/rules/5e/combat", ("L'ordine di combattimento", "Movimento e posizione", "Copertura")),
            ("/catalog/skills/5.5e/acrobatics", ("Caratteristica", "DES", "Rimani in piedi")),
            ("/catalog/damage-types/5.5e/fire", ("Fuoco", "Fiamme", "Copia Markdown")),
            ("/catalog/classes/5.5e/barbarian", ("Dado vita", "Benefici automatici", "Ira", "Attacco irruento")),
            ("/catalog/subclasses/5.5e/path-of-the-berserker?class_slug=barbarian",
             ("Barbaro", "Frenesia", "Ira incontenibile", "Ritorsione")),
            ("/catalog/backgrounds/5.5e/acolyte", ("Benefici", "Iniziato alla magia", "Intuizione", "Religione")),
            ("/catalog/species/5.5e/dragonborn", ("Taglia", "Velocità", "Tratti", "Discendenza draconica")),
            ("/catalog/proficiencies/5.5e/light-armor", ("Ambito", "Armature leggere", "Classi", "Guerriero")),
            ("/catalog/equipment/5.5e/acid", ("azione di Attacco", "25 mo", "Peso")),
            ("/catalog/magic-items/5.5e/cloak-of-protection", ("+1 alla Classe Armatura", "Richiede sintonia", "Rarità")),
        ):
            with self.subTest(path=path):
                response = self.page.goto(self.base + path, wait_until="domcontentloaded")
                self.assertEqual(response.status, 200)
                self.page.evaluate("document.fonts.ready")
                article = self.page.locator("article.item-content")
                text = " ".join(article.inner_text().split())
                end = 0
                for expected in order:
                    start = text.find(expected, end)
                    self.assertGreaterEqual(start, 0, (expected, path, text[:400]))
                    end = start + len(expected)
                if path == "/catalog/backgrounds/5.5e/acolyte":
                    article.get_by_role("tab", name="Equipaggiamento").click()
                    expect(article.get_by_role("heading", name="Equipaggiamento iniziale")).to_be_visible()
                    alternatives = article.locator(".catalog-alternatives > li")
                    expect(alternatives).to_have_count(2)
                    expect(alternatives.first).to_contain_text("8 mo")
                    expect(alternatives.last).to_have_text("50 mo")
                self.assertLessEqual(self.page.evaluate("document.documentElement.scrollWidth"), 390)
                # Body margins can mask a table that already overflows its reading column.
                clipped = article.evaluate("""el => [...el.querySelectorAll(':scope > section')]
                    .filter(part => part.scrollWidth > part.clientWidth + 1)
                    .map(part => part.className)""")
                self.assertEqual(clipped, [], path)

    @unittest.skipUnless(os.getenv("BASE_URL"), "requires both imported editions")
    def test_JourneyDrag_keep_the_dragons_edition_and_reading_position(self):
        self.page.set_default_timeout(10000)
        self.home("?edition=5.5e")
        self.ready()
        self.query.fill("drago")
        results = self.page.locator("#landing-search-results")
        name = "Drago rosso adulto"
        grip = results.get_by_role("button", name="Sposta " + name, exact=True)
        more = results.get_by_role("button", name="Altri risultati")
        while not grip.count() and more.count():
            more.click()
        grip.evaluate("el => el.scrollIntoView({block:'center', behavior:'instant'})")
        table = self.page.locator(".desk-table")
        self.drag(results, name, table, x=0.75)
        card = self.page.get_by_role("article", name=name)
        expect(card).to_contain_text("Mostro · 2024")
        self.page.reload(wait_until="domcontentloaded")
        self.ready()
        self.assertGreater(card.bounding_box()["x"], 800)
        card.locator("h2 a").click()
        reading = self.page.locator(".desk-reader-body")
        expect(reading.get_by_role("heading", name=name, exact=True)).to_be_visible()
        reading.evaluate("el => el.scrollTop = 300")
        self.page.keyboard.press("Escape")
        expect(card.locator("h2 a")).to_be_focused()
        self.page.locator("#landing-search-edition").select_option("5e")
        self.ready()
        summary = self.drawer().locator("summary")
        self.drag(card, name, summary)
        expect(summary).to_contain_text("Cassetto (1)")
        summary.click()
        self.drag(self.drawer(), name, table, x=0.25)
        expect(card).to_contain_text("Mostro · 2024")
        expect(summary).to_contain_text("Cassetto (0)")
        summary.click()
        card.locator("h2 a").click()
        expect(reading.get_by_role("heading", name=name, exact=True)).to_be_visible()
        self.assertEqual(reading.evaluate("el => el.scrollTop"), 300)
        self.page.keyboard.press("Escape")
        expect(card.locator("h2 a")).to_be_focused()
        expect(self.page.locator(".desk-float")).to_have_count(0)
        self.drag(card, name, self.query)
        expect(card).to_have_count(0)
        expect(self.query).to_have_value("drago")
        expect(self.page.locator("#landing-search-edition")).to_have_value("5e")

    @unittest.skipUnless(os.getenv("BASE_URL"), "requires both imported editions")
    def test_JourneyA_spell_ruling_during_a_passage_outage(self):
        self.page.context.grant_permissions(["clipboard-read", "clipboard-write"])
        self.page.set_default_timeout(10000)
        held = []
        self.page.route("**/dashboard/passages?*", lambda r: held.append(r))
        self.home("?edition=5.5e")
        self.ready()
        result = self.page.locator("#landing-search-results a").first
        for spelling in ("palla di fu", "fireball", "pala fuoco"):
            self.query.fill(spelling)
            expect(result).to_have_attribute("href", "/catalog/spells/5.5e/fireball")
            expect(result).to_contain_text("3° livello · 45 metri · azione")
        self.query.press("Enter")
        expect(self.page).to_have_url(self.base + "/catalog/spells/5.5e/fireball")
        answer = self.page.get_by_text("Metà dei danni", exact=True).first
        expect(answer).to_be_in_viewport()
        answer.evaluate("""element => {
            window.getSelection().selectAllChildren(element);
            element.dispatchEvent(new MouseEvent("mouseup", { bubbles: true }));
        }""")
        self.page.wait_for_function("async () => (await navigator.clipboard.readText()).trim() === 'Metà dei danni'")
        self.page.go_back(wait_until="domcontentloaded")
        self.ready()
        expect(self.query).to_have_value("pala fuoco")
        expect(result).to_contain_text("Palla di fuoco")
        expect(result).to_be_in_viewport()

    @unittest.skipUnless(os.getenv("BASE_URL"), "requires both imported editions")
    def test_JourneyB_keep_the_turn_visible_across_a_browser_restart(self):
        profile = tempfile.TemporaryDirectory()
        self.addCleanup(profile.cleanup)
        context = self.persistent_page(profile.name)
        self.home("?edition=5.5e")
        self.ready()
        keyboard = self.page.keyboard
        keyboard.press("/")
        keyboard.type("fuga agile")
        path = "/catalog/monsters/5.5e/goblin-warrior"
        target = self.results.locator(f'a[href="{path}"]')
        expect(target).to_contain_text("Fuga agile")
        for _ in range(self.results.locator("a").count()):
            keyboard.press("ArrowDown")
            if target.evaluate("el => el === document.activeElement"):
                break
        expect(target).to_be_focused()
        keyboard.press("Shift+Enter")
        goblin = self.page.get_by_role("article", name="Goblin guerriero")
        expect(goblin).to_be_focused()
        excerpt = goblin.locator(".desk-card-compact").inner_text()
        self.assertIn("Fuga agile", excerpt)
        self.assertIn("Disimpegno o Nascondersi", excerpt)
        keyboard.press("/")
        keyboard.type("prono")
        keyboard.press("ArrowDown")
        condition = self.results.get_by_role("link").first
        expect(condition).to_be_focused()
        expect(goblin.locator("mark")).to_be_in_viewport()
        keyboard.press("Enter")
        reader = self.page.get_by_role("dialog")
        expect(reader).to_contain_text("Movimento limitato")
        keyboard.press("Escape")
        expect(condition).to_be_focused()
        keyboard.press("Shift+Enter")
        other = self.page.get_by_role("article", name="Prono")
        expect(other).to_be_focused()
        other.get_by_role("button", name="Metti da parte").press("Enter")
        goblin.locator("h2 a").press("Enter")
        expect(self.page.locator("#desk-reader [data-passage] mark")).to_have_text("Fuga agile")
        expect(self.page.locator("#desk-reader [data-passage] mark")).to_be_in_viewport()
        keyboard.press("Escape")
        expect(goblin.locator(".desk-card-compact")).to_have_text(excerpt, use_inner_text=True)
        context.close()

        self.persistent_page(profile.name)
        self.home()
        self.ready()
        expect(self.page.locator(".desk-card-compact")).to_have_text(excerpt, use_inner_text=True)
        self.drawer().locator("summary").press("Enter")
        expect(self.drawer().locator("li span")).to_have_text(["Prono · 2024"])

    @unittest.skipUnless(os.getenv("BASE_URL"), "requires both imported editions")
    def test_JourneyTouch_goblin_and_prone(self):
        self.touch_page()
        self.home("?edition=5.5e")
        self.ready()
        self.query.fill("fuga agile")
        self.page.get_by_role("button", name="Fissa Goblin guerriero", exact=True).tap()
        card = self.page.get_by_role("article", name="Goblin guerriero")
        expect(card.locator("mark")).to_be_in_viewport()
        expect(card).to_contain_text("Disimpegno o Nascondersi")
        self.query.fill("prono")
        self.page.locator('#landing-search-results a[href="/catalog/conditions/5.5e/prone"]').tap()
        reader = self.page.get_by_role("dialog")
        expect(reader).to_contain_text("Movimento limitato")
        reader.get_by_label("Chiudi dettaglio").tap()
        expect(reader).to_have_count(0)
        expect(card.locator("mark")).to_have_text("Fuga agile")
        expect(card.locator("mark")).to_be_in_viewport()

    @unittest.skipUnless(os.getenv("BASE_URL"), "requires both imported editions")
    def test_JourneyC_read_accents_and_recover_missing_passages(self):
        self.home("?edition=5.5e")
        self.ready()
        self.page.route("**/dashboard/passages?*", lambda r: r.abort(), times=1)
        self.query.fill("meta dei danni subiti")
        results = self.page.locator("#landing-search-results")
        expect(results.get_by_text("Ricerca nel testo non disponibile")).to_be_visible()
        results.get_by_role("button", name="Riprova").click()
        for title, phrase in (("Concentrazione", "metà dei danni subiti"),
                              ("Combattimento", "i gradi non sono cumulativi")):
            if title == "Combattimento":
                self.query.fill(phrase)
                expect(results.get_by_text("Copertura", exact=True)).to_be_visible()
            expect(results.locator("mark").first).to_have_text(phrase)
            self.query.press("ArrowDown")
            expect(results.get_by_role("link").first).to_be_focused()
            self.page.keyboard.press("Shift+Enter")
            card = self.page.get_by_role("article", name=title)
            expect(card.locator("mark")).to_have_text(phrase)
            card.locator("h2 a").click()
            selected = self.page.locator("#desk-reader [data-passage] mark, #desk-reader mark[data-passage]")
            expect(selected.first).to_be_in_viewport()
            self.assertEqual("".join(selected.all_inner_texts()), phrase)
            self.page.keyboard.press("Escape")

    @unittest.skipUnless(os.getenv("BASE_URL"), "requires both imported editions")
    def test_JourneyAliases_distinguish_same_name_and_rarity(self):
        self.home("?edition=5e")
        self.ready()
        self.query.fill("pietra di ioun")
        results = self.page.locator("#landing-search-results a")
        for slug, description in (("absorption", "Ioun Stone of Absorption"), ("agility", "Ioun Stone of Agility")):
            link = self.page.locator(f'#landing-search-results a[href$="/ioun-stone-of-{slug}"]')
            expect(link).to_contain_text("Rarità Molto raro")
            expect(link).to_contain_text(description)
        self.assertEqual(len(set(results.all_inner_texts())), results.count())
        self.page.locator("#landing-search-edition").select_option("5.5e")
        self.ready()
        self.query.fill("scudo")
        for kind in ("equipment", "magic-items", "spells"):
            href = f"/catalog/{kind}/5.5e/shield"
            expect(self.page.locator(f'#landing-search-results a[href="{href}"]')).to_have_count(1)

    @unittest.skipUnless(os.getenv("BASE_URL"), "requires both imported editions")
    def test_long_rule_index_opens_the_chosen_heading_after_reload(self):
        self.page.set_viewport_size({"width": 390, "height": 844})
        path = self.base + "/catalog/rules/5.5e/combat"
        self.page.goto(path, wait_until="domcontentloaded")
        reader = self.page.get_by_role("dialog")
        index = reader.get_by_role("tab", name="Indice")
        expect(index).to_have_count(1, timeout=1500)
        index.click()
        jump = reader.get_by_role("link", name="Effettuare un attacco", exact=True)
        fragment = jump.get_attribute("href")
        jump.click()
        expect(self.page).to_have_url(path + fragment)
        for reload in (False, True):
            if reload:
                self.page.reload(wait_until="domcontentloaded")
            expect(reader.get_by_role("tab", name="Regola")).to_have_attribute("aria-selected", "true")
            heading = reader.locator(fragment)
            expect(heading).to_be_in_viewport()
            tabs = reader.get_by_role("tablist").bounding_box()
            self.assertGreaterEqual(heading.bounding_box()["y"], tabs["y"] + tabs["height"] - 1)

    @unittest.skipUnless(os.getenv("BASE_URL"), "requires both imported editions")
    def test_travel_table_scrolls_without_splitting_terrain_names(self):
        self.page.set_viewport_size({"width": 390, "height": 844})
        self.page.goto(self.base + "/catalog/rules/5.5e/travel-pace", wait_until="domcontentloaded")
        table = self.page.locator("#desk-reader table").first
        region = table.locator("..")
        self.assertTrue(region.evaluate("el => el.scrollWidth > el.clientWidth"))
        expect(region).to_have_attribute("tabindex", "0")
        label = table.get_by_role("rowheader", name="Montagna")
        label.scroll_into_view_if_needed()
        # The distance cell may occupy two lines. Measure only the terrain label.
        self.assertEqual(label.evaluate("""el => {
            const text = document.createRange();
            text.selectNodeContents(el);
            return text.getClientRects().length;
        }"""), 1)
        start = label.bounding_box()
        region.evaluate("el => { el.scrollLeft = el.scrollWidth }")
        self.assertAlmostEqual(start["x"], label.bounding_box()["x"], delta=1)
        self.assertTrue(label.evaluate("""el => {
            const box = el.getBoundingClientRect();
            return document.elementFromPoint(box.x + 5, box.y + 5) === el;
        }"""))
        self.assertTrue(self.page.locator(".desk-reader-body").evaluate("el => el.scrollWidth <= el.clientWidth"))

    @unittest.skipUnless(os.getenv("BASE_URL"), "requires both imported editions")
    def test_class_progression_keeps_whole_column_labels(self):
        self.page.goto(self.base + "/catalog/classes/5.5e/wizard", wait_until="domcontentloaded")
        table = self.page.locator(".catalog-class-progressions table")
        for width in (1366, 820, 660):
            with self.subTest(width=width):
                self.page.set_viewport_size({"width": width, "height": 768})
                self.assertTrue(table.evaluate("""table => {
                    const range = document.createRange();
                    const words = table.querySelectorAll('thead th');
                    for (const cell of words) {
                        const text = cell.firstChild;
                        for (const word of text.data.matchAll(/[^ ]+/g)) {
                            range.setStart(text, word.index);
                            range.setEnd(text, word.index + word[0].length);
                            if (range.getClientRects().length > 1) return false;
                        }
                    }
                    return table.scrollWidth <= table.parentElement.clientWidth;
                }"""))

    @unittest.skipUnless(os.getenv("BASE_URL"), "requires both imported editions")
    def test_feature_link_opens_its_tab_and_survives_reload(self):
        self.page.set_viewport_size({"width": 390, "height": 844})
        path = self.base + "/catalog/classes/5.5e/barbarian"
        self.page.goto(path, wait_until="domcontentloaded")
        reader = self.page.get_by_role("dialog")
        link = reader.locator('.catalog-class-progressions a[href^="#class-feature-"]').first
        fragment = link.get_attribute("href")
        link.click()
        expect(self.page).to_have_url(path + fragment)
        for refresh in (False, True):
            if refresh:
                self.page.reload(wait_until="domcontentloaded")
            expect(reader.get_by_role("tab", name="Privilegi")).to_have_attribute("aria-selected", "true")
            expect(reader.locator(fragment + " h3").first).to_be_in_viewport()
        reader.get_by_role("tab", name="Progressione").click()
        expect(self.page).to_have_url(path)
        expect(link).to_be_visible()
        subclass = reader.locator('a[href*="#subclass-feature-"]').first
        target = subclass.get_attribute("href")
        subclass.click()
        expect(self.page).to_have_url(self.base + target)
        expect(reader.locator("#" + target.split("#")[1] + " h3").first).to_be_in_viewport()
        self.page.go_back()
        expect(subclass).to_be_in_viewport()

    @unittest.skipUnless(os.getenv("BASE_URL"), "requires both imported editions")
    def test_mobile_tabs_fit_and_leave_the_selected_feature_visible(self):
        self.page.set_viewport_size({"width": 390, "height": 844})
        self.page.goto(self.base + "/catalog/classes/5.5e/wizard", wait_until="domcontentloaded")
        reader = self.page.get_by_role("dialog")
        tabs = reader.get_by_role("tablist")
        expect(tabs.get_by_role("tab")).to_have_count(4)
        for width in (390, 320, 768):
            self.page.set_viewport_size({"width": width, "height": 844})
            self.assertTrue(tabs.evaluate("el => el.scrollWidth <= el.clientWidth"), width)
            for tab in tabs.get_by_role("tab").all():
                expect(tab).to_be_in_viewport(ratio=1)
                self.assertGreaterEqual(tab.bounding_box()["height"], 44)
        self.page.set_viewport_size({"width": 390, "height": 844})
        reader.get_by_role("tab", name="Competenze").click()
        expect(reader.get_by_role("heading", name="Competenze iniziali")).to_be_visible()
        expect(reader.get_by_role("heading", name="Multiclasse")).to_be_visible()
        reader.get_by_role("tab", name="Progressione").click()
        link = reader.locator('.catalog-class-progressions a[href^="#class-feature-"]').nth(5)
        target = reader.locator(link.get_attribute("href"))
        link.click()
        expect(target).to_be_in_viewport()
        bar = tabs.bounding_box()
        self.assertGreaterEqual(target.bounding_box()["y"], bar["y"] + bar["height"] - 1)

    @unittest.skipUnless(os.getenv("BASE_URL"), "requires both imported editions")
    def test_V06_wizard_level_labels_stay_with_their_slots(self):
        self.page.set_viewport_size({"width": 390, "height": 844})
        self.page.set_default_timeout(12000)
        self.page.goto(self.base + "/srd/classi/5e/mago", wait_until="domcontentloaded")
        self.page.get_by_role("tab", name="Incantesimi").click()
        progress = self.page.get_by_role("region", name="Tabella della progressione per livello")
        expect(progress.locator("tbody tr")).to_have_count(20)
        progress.focus()
        self.page.keyboard.press("ArrowRight")
        self.page.wait_for_function("() => document.activeElement.scrollLeft > 0", timeout=1500)
        progress.evaluate("el => el.scrollLeft = el.scrollWidth")
        row = progress.get_by_role("row").last
        last_level = row.get_by_role("rowheader", name="20°")
        expect(last_level).to_have_count(1)
        self.assertGreaterEqual(last_level.bounding_box()["x"], progress.bounding_box()["x"] - 1)
        last_slot = row.get_by_role("cell").last
        self.assertLessEqual(last_slot.bounding_box()["x"] + last_slot.bounding_box()["width"], 390)
        expect(last_slot).to_have_text("1")
        self.assertEqual(self.page.evaluate("document.documentElement.scrollWidth"), 390)

    @unittest.skipUnless(os.getenv("BASE_URL"), "requires both imported editions")
    def test_V07_check_range_and_area_without_scrolling(self):
        self.page.set_default_timeout(12000)
        self.page.goto(self.base + "/catalog/spells/5.5e/fireball", wait_until="domcontentloaded")
        article = self.page.locator("article[data-catalog-resource]")
        casting = article.get_by_role("region", name="Distanza e lancio", exact=True)
        for label in ("Gittata", "45 metri", "Tempo di lancio", "azione"):
            expect(casting.get_by_text(label, exact=True)).to_be_in_viewport(ratio=1)
        expect(article.get_by_text("Area di effetto: Raggio 6 m", exact=True)).to_be_in_viewport(ratio=1)
        self.assertEqual(self.page.evaluate("scrollY"), 0)
        self.page.set_viewport_size({"width": 390, "height": 844})
        first = article.locator(".catalog-spell-resolution")
        scaling = article.locator(".catalog-spell-scaling")
        expect(first).to_be_in_viewport()
        expect(scaling).to_be_hidden()
        self.assertGreater(casting.bounding_box()["y"], first.bounding_box()["y"])
        article.get_by_role("tab", name="Progressione").click()
        expect(scaling).to_be_visible()
        expect(scaling.get_by_text("14d6 Fuoco", exact=True)).to_be_in_viewport()
        self.assertEqual(self.page.evaluate("document.documentElement.scrollWidth"), 390)

    @unittest.skipUnless(os.getenv("BASE_URL"), "requires both imported editions")
    def test_V08_reader_links_and_edition_are_legible_in_both_themes(self):
        self.page.set_default_timeout(12000)
        article = self.page.locator("article[data-catalog-resource]")
        for theme in ("Chiaro", "Scuro"):
            self.home()
            self.page.get_by_role("radio", name=theme).press("Space")
            self.page.goto(self.base + "/catalog/monsters/5.5e/goblin-warrior", wait_until="domcontentloaded")
            self.page.wait_for_function("dark => document.documentElement.classList.contains('dark') === dark",
                                        arg=theme == "Scuro")
            self.page.evaluate("() => Promise.all(document.getAnimations().map(anim => anim.finished))")
            ratios = article.locator(".catalog-edition, .catalog-monster-combat a, .catalog-monster-turn a").evaluate_all(
                """elements => {
                    function luminance(rgb) {
                        const [r, g, b] = rgb.match(/[0-9.]+/g).map(v => {
                            const n = Number(v) / 255;
                            return n <= 0.04045 ? n / 12.92 : ((n + 0.055) / 1.055) ** 2.4;
                        });
                        return 0.2126 * r + 0.7152 * g + 0.0722 * b;
                    }
                    return elements.map(el => {
                        let surface = el;
                        while (surface.parentElement && getComputedStyle(surface).backgroundColor === "rgba(0, 0, 0, 0)") {
                            surface = surface.parentElement;
                        }
                        const a = luminance(getComputedStyle(el).color);
                        const b = luminance(getComputedStyle(surface).backgroundColor);
                        return [el.textContent, (Math.max(a, b) + .05) / (Math.min(a, b) + .05)];
                    });
                }""")
            self.assertGreaterEqual(len(ratios), 3)
            for label, ratio in ratios:
                self.assertGreaterEqual(ratio, 4.5, (theme, label, ratio))

    @unittest.skipUnless(os.getenv("BASE_URL"), "requires both imported editions")
    def test_reader_copies_a_desktop_selection_and_respects_touch(self):
        for touch in (False, True):
            with self.subTest(touch=touch):
                if touch:
                    self.touch_page()
                self.page.add_init_script("""
                    window.copied = 'untouched';
                    Object.defineProperty(navigator, 'clipboard', {value: {
                        writeText: async text => { window.copied = text; }
                    }});
                """)
                self.page.goto(self.base + "/catalog/spells/5.5e/fireball", wait_until="domcontentloaded")
                selected = self.page.locator(".catalog-spell-quick dt").last.evaluate("""term => {
                    const group = term.parentElement;
                    const selection = window.getSelection();
                    selection.selectAllChildren(group);
                    group.dispatchEvent(new MouseEvent("mouseup", {bubbles: true}));
                    return selection.toString();
                }""")
                # WebKit includes the final block break in the selection.
                casting_time = "Tempo di lancio\nazione"
                self.assertEqual(selected.removesuffix("\n"), casting_time)
                self.assertEqual(self.page.evaluate("window.copied"), "untouched" if touch else casting_time)

    @unittest.skipUnless(os.getenv("BASE_URL"), "requires both imported editions")
    def test_copy_from_the_reader_without_clipboard_access(self):
        self.page.add_init_script("""
            Object.defineProperty(navigator, 'clipboard', {value: undefined});
            document.execCommand = () => false;
        """)
        self.page.goto(self.base + "/catalog/spells/5.5e/fireball", wait_until="domcontentloaded")
        reader = self.page.locator("#desk-reader")
        for fmt, close in (("JSON", "keyboard"), ("Markdown", "button")):
            button = reader.get_by_role("button", name="Copia " + fmt)
            button.click()
            field = self.page.locator(".copy-text-area")
            expect(field).to_be_focused()
            self.assertEqual(field.evaluate("t => t.value.slice(t.selectionStart, t.selectionEnd)"),
                             reader.locator("#catalog-" + fmt.lower()).text_content())
            if close == "keyboard":
                self.page.keyboard.press("Escape")
            else:
                self.page.locator(".copy-text-close").click()
            expect(field).to_have_count(0)
            expect(reader).to_be_visible()
            expect(button).to_be_focused()
        self.page.keyboard.press("Escape")
        expect(reader).not_to_be_visible()

    def test_H09_search_uses_only_the_sidebar(self):
        self.home()
        rail = self.page.get_by_role("complementary", name="Consultazione")
        form = self.page.get_by_role("search")
        expect(rail.get_by_role("search")).to_have_count(1)
        expect(self.page.locator("header.site-nav")).to_have_count(0)
        expect(rail.get_by_role("combobox", name="Edizione")).to_be_visible()
        column = rail.bounding_box()
        search = form.bounding_box()
        desk = self.page.locator(".desk-table").bounding_box()
        self.assertLessEqual(search["x"] + search["width"], column["x"] + column["width"])
        self.assertLessEqual(search["y"] + search["height"], self.page.locator(".desk-rail").bounding_box()["y"])
        self.assertEqual(desk["y"], 0)
        self.assertEqual(desk["height"], 768)
        self.page.get_by_text("Supporto, crediti e licenze", exact=True).click()
        expect(rail.locator("footer")).to_be_visible()
        self.assertEqual(form.bounding_box(), search)
        self.page.keyboard.press("/")
        expect(self.query).to_be_focused()
        self.assertEqual(self.page.evaluate("scrollY"), 0)

    def test_C16_reader_leaves_card_positions_untouched(self):
        pending = []
        self.page.route("**/dashboard/entry?*", lambda r: pending.append(r))
        *_, last = self.pin_names("Prono", "Vantaggio", "Attacco", "Scudo", "Fuga", "Luce")
        deck = self.page.locator(".desk-cards")
        before = last.bounding_box()
        title = last.locator("h2 a")
        with self.page.expect_request("**/dashboard/entry?*"):
            title.press("Enter")
        pending[0].fulfill(content_type="text/html", body=self.entry_html())
        expect(self.page.locator("#desk-reader [data-passage]")).to_be_visible()
        self.page.keyboard.press("Escape")
        expect(title).to_be_focused()
        self.assertEqual(last.bounding_box(), before)
        self.assertEqual(deck.evaluate("el => el.scrollLeft"), 0)
        self.assertEqual(self.page.evaluate("[scrollX, scrollY]"), [0, 0])

    def test_C17_a_single_visible_column_still_fills_vertically(self):
        self.page.set_viewport_size({"width": 1024, "height": 740})
        cards = self.pin_names("Prono", "Vantaggio", "Attacco", "Scudo", "Fuga")
        first, second = cards[:2]
        self.assertAlmostEqual(first.bounding_box()["x"], second.bounding_box()["x"], delta=1)
        self.assertGreater(second.bounding_box()["y"], first.bounding_box()["y"] + first.bounding_box()["height"])
        deck = self.page.locator(".desk-cards")
        self.assertGreater(deck.evaluate("el => el.scrollLeft"), 0)
        expect(cards[-1]).to_be_in_viewport(ratio=0.99)
        expect(self.page.get_by_role("group", name="Cambia scheda")).to_have_count(0)
        self.page.set_viewport_size({"width": 390, "height": 844})
        expect(self.page.get_by_role("group", name="Cambia scheda")).to_contain_text("5 / 5")
        expect(cards[-1]).to_be_in_viewport(ratio=0.99)
        expect(cards[-2]).not_to_be_in_viewport()

    def test_C18_keep_keyboard_focus_visible_when_columns_reflow(self):
        *_, last = self.pin_names("Prono", "Vantaggio", "Attacco", "Scudo", "Fuga", "Luce")
        expect(last).to_be_focused()
        for width, height in ((1366, 568), (1024, 740), (1366, 768)):
            self.page.set_viewport_size({"width": width, "height": height})
            expect(last).to_be_in_viewport(ratio=0.99)
            expect(last).to_be_focused()
            self.assertEqual(self.page.evaluate("[scrollX, scrollY]"), [0, 0])
        self.assertEqual(self.page.locator(".desk-cards").evaluate("el => el.scrollLeft"), 0)

    def test_C19_use_available_width_for_more_readable_columns(self):
        self.page.set_viewport_size({"width": 1920, "height": 720})
        cards = self.pin_names(
            "Prono", "Attacco", "Vantaggio", "Scudo", "Fuga", "Luce", "Passo", "Dardo", "Riposo", "Corda"
        )
        for width, count in ((1920, 3), (2560, 4)):
            self.page.set_viewport_size({"width": width, "height": 720})
            expect(cards[-1]).to_be_in_viewport(ratio=0.99)
            left = self.page.locator(".desk-cards").bounding_box()["x"]
            boxes = [card.bounding_box() for card in cards]
            visible = {box["x"] for box in boxes if box["x"] >= left and box["x"] + box["width"] <= width}
            self.assertEqual(len(visible), count)
            self.assertGreaterEqual(boxes[0]["width"], 420)
            self.assertEqual(self.page.evaluate("document.documentElement.scrollWidth"), width)


    @unittest.skipUnless(os.getenv("BASE_URL"), "requires both imported editions")
    def test_T09_short_result_and_pin_open_the_full_ruling(self):
        self.home("?edition=5.5e")
        self.ready()
        self.query.fill("prono")
        link = self.page.locator('#landing-search-results a[href="/catalog/conditions/5.5e/prone"]')
        expect(link.locator("mark")).to_have_text("prono")
        excerpt = link.locator(".desk-excerpt")
        expect(excerpt).to_contain_text("…")
        self.assertLessEqual(len(excerpt.inner_text()), 125)
        ruling = "metà della sua velocità (arrotondata per difetto) per rialzarsi"
        link.press("Shift+Enter")
        card = self.page.locator(".desk-card")
        expect(card.locator(".desk-excerpt")).to_have_text(excerpt.text_content())
        card.locator("h2 a").click()
        expect(self.page.get_by_role("dialog")).to_contain_text(ruling)


    def test_M05_pin_a_late_passage_from_the_touch_result(self):
        self.touch_page()
        held = []
        self.page.route("**/dashboard/passages?*", lambda r: held.append(r))
        href = "/catalog/conditions/5.5e/prone"
        self.lookup({"name": "Prono", "kind": "Condizione", "href": href})
        with self.page.expect_request("**/dashboard/passages?*"):
            self.query.fill("prono")
        pin = self.results.get_by_role("button", name="Fissa Prono")
        expect(pin).to_be_visible()
        held[0].fulfill(json={"items": [{"href": href, "match": "prono", "after": ", puoi strisciare.", "at": "p"}]})
        expect(self.results.locator("mark")).to_have_text("prono")
        pin.tap()
        expect(self.page.locator(".desk-card-compact")).to_contain_text("prono, puoi strisciare.")

    @unittest.skipUnless(os.getenv("BASE_URL"), "requires both imported editions")
    def test_V09_repeated_class_feature_names_link_to_their_own_rulings(self):
        self.page.goto(self.base + "/catalog/classes/5.5e/barbarian", wait_until="domcontentloaded")
        headings = self.page.locator(".item-content h3").filter(has_text="Colpo brutale migliorato")
        expect(headings).to_have_count(2)
        expect(headings.first.locator(".heading-anchor")).to_have_attribute("href", "#colpo-brutale-migliorato")
        for heading in headings.all():
            self.assertTrue(heading.evaluate("""node =>
                document.getElementById(node.querySelector('.heading-anchor').hash.slice(1)) === node
            """), "The copied link must reach the chosen improvement, even when titles repeat")


if __name__ == "__main__":
    unittest.main(verbosity=2)
