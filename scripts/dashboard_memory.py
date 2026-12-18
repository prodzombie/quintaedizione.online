"""Retention checks for the real dashboard, run via test-dashboard.py -k test_V03."""

import json
from pathlib import Path

from playwright.sync_api import expect

from dashboard_metrics import QUERIES, fresh_page, ready, settle_passages


# Only the application may own measured objects. Each payload and all its rows
# share a weakly held marker, so even one surviving row keeps that batch visible.
LIFETIMES = """(() => {
    const owners = new WeakMap(), lists = [], responses = [], views = [];
    function track(payload) {
        const marker = {};
        owners.set(payload, marker);
        if (payload.items) {
            owners.set(payload.items, marker);
            for (const row of payload.items) owners.set(row, marker);
        }
        return new WeakRef(marker);
    }
    const originalJSON = Response.prototype.json;
    Response.prototype.json = async function() {
        const payload = await originalJSON.call(this);
        const url = new URL(this.url);
        if (url.pathname === '/dashboard/names') {
            lists.push({edition: url.searchParams.get('edition'), batch: track(payload)});
        } else if (['/dashboard/preview', '/dashboard/passages'].includes(url.pathname)) {
            responses.push(track(payload));
        }
        return payload;
    };
    const originalFetch = window.fetch;
    window.fetch = async (...args) => {
        if (new URL(args[0], location.href).pathname === '/dashboard/names') {
            window.fetch = originalFetch;
            await new Promise(resolve => window.releaseNames = resolve);
            delete window.releaseNames;
        }
        return originalFetch(...args);
    };
    addEventListener('DOMContentLoaded', () => {
        new MutationObserver(changes => {
            for (const change of changes) {
                for (const node of change.addedNodes) {
                    if (node.matches?.('.desk-card, .item-content, .desk-hit'))
                        views.push(new WeakRef(node));
                }
            }
        }).observe(document.querySelector('#page-root'), {childList: true, subtree: true});
    });
    window.lifetimes = () => ({
        edition: document.getElementById('landing-search-edition').value,
        lists: lists.filter(x => x.batch.deref()).map(x => x.edition),
        responses: responses.filter(x => x.deref()).length,
        cards: document.querySelectorAll('.desk-card').length,
        detached: views.filter(x => x.deref()?.isConnected === false).length,
    });
})()"""


def renderer_memory(session):
    # The kernel records the peak even between samples. On other platforms we
    # still collect CDP's per-page heap and DOM counters.
    renderers = session.send("SystemInfo.getProcessInfo")["processInfo"]
    readings = []
    for process in renderers:
        if process["type"] != "renderer":
            continue
        path = Path("/proc") / str(process["id"]) / "status"
        try:
            fields = {line.partition(":")[0]: int(line.split()[1]) for line in
                      path.read_text().splitlines() if line.startswith(("VmHWM:", "VmRSS:"))}
        except OSError:
            continue
        if fields:
            readings.append((fields["VmHWM"], fields["VmRSS"]))
    if not readings:
        return {}
    peak, current = max(readings)
    return {"peak_rss_kib": peak, "rss_kib": current}


def measure_lifetimes(browser, base):
    checkpoints = {}
    with fresh_page(browser) as (page, cdp):
        system = browser.new_browser_cdp_session()
        page.add_init_script(LIFETIMES)
        page.goto(base + "/?edition=5.5e", wait_until="domcontentloaded")
        page.wait_for_function("() => !!window.releaseNames")
        query = page.locator("#landing-search-query")
        selector = page.locator("#landing-search-edition")
        cards = page.locator(".desk-card")

        def sample(label):
            # Flush mutations and any previous WeakRef reads in separate tasks.
            page.evaluate("new Promise(r => requestAnimationFrame(() => requestAnimationFrame(r)))")
            cdp.send("HeapProfiler.collectGarbage")
            cdp.send("HeapProfiler.collectGarbage")
            counters = cdp.send("Memory.getDOMCounters")
            stats = {
                "heap_kib": round(cdp.send("Runtime.getHeapUsage")["usedSize"] / 1024),
                **renderer_memory(system), "nodes": counters["nodes"],
                **page.evaluate("window.lifetimes()"),
            }
            checkpoints[label] = stats
            print("Memory", label, json.dumps(stats), flush=True)

        def open_cards(number):
            query.fill("p")
            hits = page.locator(".desk-hit .desk-pin")
            for i in range(number):
                hits.nth(i).click()
                card = cards.nth(i)
                card.locator("h2 a").click()
                expect(page.locator("#desk-reader article")).to_be_visible(timeout=15_000)
                page.keyboard.press("Escape")
                expect(card.locator("h2 a")).to_be_focused()
            query.fill("")

        def close_cards():
            while cards.count():
                cards.last.locator(".desk-card-close").click()
            query.focus()

        sample("list held")
        page.evaluate("window.releaseNames()")
        ready(page)
        sample("ready")
        for i, text in enumerate(QUERIES * 10, start=1):
            query.fill(text)
            if len(text) >= 3:
                settle_passages(page)
            if text == "fireball":
                query.press("ArrowDown")
                page.keyboard.press("Enter")
                expect(page.locator("#desk-reader")).to_contain_text("Una scia")
                page.keyboard.press("Escape")
                expect(page.locator(".desk-result").first).to_be_focused()
                query.focus()
            if i in (10, 50, 100):
                query.fill("")
                sample(f"{i} searches")
        open_cards(10)
        sample("10 pinned")
        close_cards()
        sample("10 closed")
        for i, edition in enumerate(("5e", "5.5e", "5e", "5.5e", "5e"), start=1):
            selector.select_option(edition)
            ready(page)
            sample(f"swap {i}")
        for i in range(1, 6):
            open_cards(1)
            close_cards()
            sample(f"cycle {i}")
        system.detach()
    return checkpoints
