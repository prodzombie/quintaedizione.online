"""Run with Playwright for Python and Chromium against the Italian SRD catalog."""

import os

from playwright.sync_api import sync_playwright


base = os.environ.get("BASE_URL", "http://127.0.0.1:8000").rstrip("/")
with sync_playwright() as playwright:
    browser = playwright.chromium.launch()
    for touch in (False, True):
        page = browser.new_page(
            has_touch=touch,
            is_mobile=touch,
            permissions=["clipboard-read", "clipboard-write"],
        )
        page.goto(base + "/catalog/spells/5.5e/fireball", wait_until="domcontentloaded")
        page.evaluate("navigator.clipboard.writeText('untouched')")
        selected = page.get_by_text("Lancio", exact=True).evaluate(
            """term => {
                const group = term.parentElement;
                const selection = window.getSelection();
                selection.selectAllChildren(group);
                group.dispatchEvent(new MouseEvent("mouseup", {bubbles: true}));
                return selection.toString();
            }"""
        )
        assert "Tempo di lancio\nazione" in selected, selected
        copied = page.evaluate("navigator.clipboard.readText()")
        assert copied == ("untouched" if touch else selected), repr(copied)
        page.close()
    browser.close()
