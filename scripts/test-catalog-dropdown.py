"""Run with Playwright for Python and Chromium against the Italian SRD catalog."""

import os

from playwright.sync_api import sync_playwright


base = os.environ.get("BASE_URL", "http://127.0.0.1:8000").rstrip("/")
with sync_playwright() as playwright:
    browser = playwright.chromium.launch()
    for width, height in ((402, 874), (1280, 800)):
        page = browser.new_page(
            viewport={"width": width, "height": height},
            is_mobile=width == 402,
            has_touch=width == 402,
        )
        page.goto(base, wait_until="domcontentloaded")
        page.locator("#landing-search-query").fill("fuoco")
        result = page.locator("#landing-search-results a").nth(2)
        result.wait_for(state="attached")

        # Scroll only the page. A locator click can scroll a clipping ancestor
        # and make a result reachable that a reader could never see.
        reachable = result.evaluate(
            """link => {
                const top = link.getBoundingClientRect().top - innerHeight / 2;
                window.scrollBy({top, behavior: 'instant'});
                const box = link.getBoundingClientRect();
                const target = document.elementFromPoint(
                    box.left + box.width / 2, box.top + box.height / 2
                );
                return link.contains(target);
            }"""
        )
        assert reachable, f"Search result obscured at {width}px"
        page.close()
    browser.close()
