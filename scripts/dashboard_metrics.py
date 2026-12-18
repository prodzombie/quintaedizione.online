"""Live acceptance measurements. Use the same entry point as the interaction tests."""

from contextlib import contextmanager
import json
from pathlib import Path
import platform
from statistics import median

from playwright.sync_api import expect


# Use final keystrokes that exercise different result sets. Each ten-input
# sequence ends in a phrase search so we can also wait for the real server.
QUERIES = (
    "p", "pa", "uoc", "palla di fu", "fireball", "palla fuoco",
    "pala fuoco", "zzxxqq", "fireb", "palla di fuoco",
)


@contextmanager
def fresh_page(browser, *, slow=False):
    context = browser.new_context(viewport={"width": 1366, "height": 768})
    try:
        page = context.new_page()
        page.set_default_timeout(30_000)
        # Third-party fonts do not participate in the lookup.
        page.route("https://fonts.**", lambda route: route.abort())
        cdp = context.new_cdp_session(page)
        if slow:
            cdp.send("Network.enable")
            cdp.send("Network.setCacheDisabled", {"cacheDisabled": True})
            cdp.send("Network.emulateNetworkConditions", {
                "offline": False, "latency": 300, "downloadThroughput": 125_000,
                "uploadThroughput": 125_000, "connectionType": "wifi",
            })
        yield page, cdp
    finally:
        context.close()


def cpu_name():
    cpuinfo = Path("/proc/cpuinfo")
    if cpuinfo.exists():
        for line in cpuinfo.read_text().splitlines():
            if line.startswith("model name"):
                return line.partition(":")[2].strip()
    return platform.processor() or platform.machine()


def display_rate(page):
    frames = page.evaluate("""async () => {
        const times = [];
        for (let i=0; i<16; i++) times.push(await new Promise(requestAnimationFrame));
        return times;
    }""")
    return round(1000 / median(b - a for a, b in zip(frames, frames[1:])), 1)


def hold_responses(page, endpoint, delay_ms):
    # Hold the real response, never replace its data with a fixture.
    page.add_init_script("""(() => {
        const original = window.fetch;
        window.fetch = async (...args) => {
            const response = await original(...args);
            if (new URL(response.url).pathname === %s) {
                await new Promise(done => setTimeout(done, %d));
            }
            return response;
        };
    })()""" % (json.dumps(endpoint), delay_ms))


def ready(page):
    expect(page.locator(".desk")).to_have_attribute("data-ready", "true", timeout=30_000)


def settle_passages(page):
    page.wait_for_function("""() => {
        const status = document.querySelector('.desk-progress');
        return status && !status.textContent.includes('Cerco anche nel testo');
    }""")
    expect(page.locator(".desk-progress")).not_to_contain_text("non disponibile")


# Capture the timestamp on the actual input, not on the Python side of the
# protocol. Observe content and visibility before paint, then wait one further
# frame. Keep the network wait outside the measured interval.
ARM_PAINT = """(field, text) => {
    field.focus();
    field.value = text.slice(0, -1);
    field.setSelectionRange(field.value.length, field.value.length);
    window.nextNamePaint = new Promise(resolve => {
        field.addEventListener("input", event => {
            const start = event.timeStamp;
            function observe() {
                const link = document.querySelector(".desk-result");
                const facts = link?.querySelector(".desk-facts");
                const status = document.querySelector(".desk-progress");
                const miss = !link && status?.textContent.includes("Nessun nome corrispondente");
                const target = miss ? status : facts;
                const rect = target?.getBoundingClientRect();
                const current = field.value === text && new URLSearchParams(location.search).get("q") === text;
                if (current && rect?.height && rect.top >= 0 && rect.bottom <= innerHeight) {
                    const row = {
                        name: link?.querySelector("strong").textContent,
                        href: link?.getAttribute("href"), facts: facts?.textContent, miss: !!miss
                    };
                    requestAnimationFrame(() => resolve({...row, ms: performance.now() - start}));
                } else if (performance.now() - start > 1000) {
                    resolve({error: "No useful local row", value: field.value, url: location.search,
                             first: link?.innerText, status: status?.textContent});
                } else requestAnimationFrame(observe);
            }
            requestAnimationFrame(observe);
        }, {capture: true, once: true});
    });
}"""


def check_sample(sample, text, edition, source):
    failure = (edition, text, sample)
    if "error" in sample:
        raise AssertionError(failure)
    if text == "zzxxqq":
        if not sample["miss"]:
            raise AssertionError(failure)
        return
    record = source.get(sample.get("href"))
    if (not record or record["facts"] != sample["facts"]
            or not record["facts"] or record["name"] != sample["name"]):
        raise AssertionError(failure)
    if text in ("p", "pa"):
        expected = "Paladino" if edition == "5e" else "Pala"
        if sample["name"] != expected:
            raise AssertionError(failure)
    elif text == "uoc":
        if "uoc" not in sample["name"].lower():
            raise AssertionError(failure)
    elif (sample["href"] != f"/catalog/spells/{edition}/fireball"
          or "45 metri" not in sample["facts"] or "3° livello" not in sample["facts"]):
        raise AssertionError(failure)


def measure_names(browser, base, edition, hold_ms):
    with fresh_page(browser, slow=True) as (page, _):
        if hold_ms:
            hold_responses(page, "/dashboard/passages", hold_ms)
        with page.expect_response("**/dashboard/names?*") as incoming:
            page.goto(f"{base}/?edition={edition}", wait_until="domcontentloaded")
        ready(page)
        data = incoming.value.json()
        source = {item["href"]: item for item in data["items"]}
        assert len(source) == len(data["items"]) and source, "expected unique searchable references"
        report = {
            "edition": edition, "revision": data["revision"], "count": len(source),
            "script": page.locator('script[src*="/dashboard."]').get_attribute("src"),
            "browser": browser.version, "cpu": cpu_name(), "hz": display_rate(page),
            "rt_ms": 300, "down_mbps": 1, "hold_ms": hold_ms,
        }
        field = page.locator("#landing-search-query")
        samples = []
        for text in QUERIES * 10:
            field.evaluate(ARM_PAINT, text)
            page.keyboard.insert_text(text[-1])
            sample = page.evaluate("window.nextNamePaint")
            check_sample(sample, text, edition, source)
            samples.append((sample["ms"], text))
            if len(text) >= 3:
                settle_passages(page)
        samples.sort()
        report.update(samples=len(samples), p95_ms=round(samples[94][0], 3),
                      worst_ms=round(samples[-1][0], 3), slowest_query=samples[-1][1])
        print("Name lookup", json.dumps(report, ensure_ascii=False), flush=True)
        return report


def measure_waits(browser, base, hold_ms):
    """Measure separate visible milestones on one cold, bandwidth-limited visit."""
    with fresh_page(browser, slow=True) as (page, _):
        for endpoint in ("names", "passages", "entry"):
            hold_responses(page, "/dashboard/" + endpoint, hold_ms)
        page.add_init_script("""(() => {
            window.waits = {};
            function timeToPaint(label, start, selector) {
                function observe() {
                    const target = document.querySelector(selector);
                    const rect = target?.getBoundingClientRect();
                    if (rect?.height && rect.top < innerHeight && rect.bottom > 0) {
                        requestAnimationFrame(() => {
                            window.waits[label] = Math.round(performance.now() - start);
                        });
                    } else requestAnimationFrame(observe);
                }
                requestAnimationFrame(observe);
            }
            timeToPaint("cold_names_ms", 0, '.desk[data-ready="true"] .desk-search');
            addEventListener("input", e => {
                if (e.target.id === "landing-search-query")
                    timeToPaint("passage_ms", e.timeStamp, ".desk-result mark");
            }, true);
            addEventListener("click", e => {
                if (e.target.matches(".desk-expand"))
                    timeToPaint("first_expansion_ms", e.timeStamp, ".desk-card-entry [data-passage]");
            }, true);
        })()""")
        page.goto(f"{base}/?edition=5.5e", wait_until="domcontentloaded")
        page.wait_for_function("() => waits.cold_names_ms")
        field = page.locator("#landing-search-query")
        field.fill("meta dei danni subiti")
        page.wait_for_function("() => waits.passage_ms")
        expect(page.locator(".desk-result mark").first).to_have_text("metà dei danni subiti")
        field.press("Shift+Enter")
        card = page.get_by_role("article", name="Concentrazione", exact=True)
        card.get_by_role("button", name="Espandi").click()
        page.wait_for_function("() => waits.first_expansion_ms")
        expect(card.locator(".desk-card-entry")).to_contain_text("metà dei danni subiti")
        waits = page.evaluate("window.waits")
        print("Waits", json.dumps({"hold_ms": hold_ms, **waits}), flush=True)
        return waits
