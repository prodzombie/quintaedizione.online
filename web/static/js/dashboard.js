// Search and pinned cards stay mounted while reading a catalog entry.
(() => {
    'use strict';

    const desk = document.querySelector('.desk');
    const reader = document.querySelector('#desk-reader');
    const initialEdition = reader.querySelector('article')?.dataset.catalogEdition;
    const searchParams = new URLSearchParams(history.state?.reader?.home?.split('?')[1] ?? location.search);
    const edition = document.querySelector('#landing-search-edition');
    const query = document.querySelector('#landing-search-query');
    const partial = document.querySelector('#desk-partial');
    const offline = document.querySelector('#desk-offline');
    const names = new Map();
    let listRequest;

    const results = document.querySelector('#landing-search-results');
    const pinTemplate = desk.querySelector('#desk-pin-template').content.firstElementChild;
    const cards = dashboardCards(desk, showPassage, updateLocations);
    const { pin } = cards;
    let pending;
    const rail = desk.querySelector('.desk-rail');
    let position = history.state?.desk;
    let visibleNames = 0;
    let passagePages = 0;

    function syncAddress(text) {
        if (reader.open) return;
        const params = new URLSearchParams({ edition: edition.value });
        if (text) params.set('q', text);
        const search = '?' + params;
        if (location.search === search) return;
        position = null;
        history.replaceState(null, '', location.pathname + search);
    }

    desk.addEventListener('click', event => {
        if (!event.target.closest('a') || event.ctrlKey || event.metaKey || event.altKey || event.shiftKey) return;
        history.replaceState({ desk: { top: rail.scrollTop, visibleNames, passagePages } }, '');
    });

    const references = new WeakMap();
    dashboardDrag(desk, cards, references);

    document.addEventListener('keydown', event => {
        if (event.key !== 'Enter' || !event.shiftKey || event.isComposing ||
            event.altKey || event.metaKey || event.ctrlKey) return;
        if (event.target === query) {
            event.preventDefault();
            results.querySelector('.desk-pin')?.click();
            return;
        }
        const hit = references.get(event.target);
        if (!hit) return;
        event.preventDefault();
        pin(hit.item, hit.edition, hit.passage);
    });

    function linkedItem(href, name, sourceEdition) {
        const known = names.get(href);
        if (known) return known;
        // An older visible pin must not require a second edition's list.
        if (name && /^\/catalog\/[\w-]+\/(?:5e|5\.5e)\/[^/]+$/.test(href) &&
            href.split('/')[3] === sourceEdition) return { href, name };
    }

    function bindEntryLinks(entry, sourceEdition) {
        for (const link of entry.querySelectorAll('a[href]')) {
            if (link.origin !== location.origin) continue;
            if (link.getAttribute('href').startsWith('#')) continue;
            const href = catalogReference(link);
            const item = linkedItem(href, link.textContent.trim(), sourceEdition);
            if (item) references.set(link, { item, edition: sourceEdition });
        }
    }

    function showPassage(target, passage) {
        const excerpt = document.createElement('span');
        excerpt.className = 'desk-excerpt';
        if (passage.heading) {
            const heading = document.createElement('b');
            heading.textContent = passage.heading;
            excerpt.append(heading);
        }
        const mark = document.createElement('mark');
        mark.textContent = passage.match;
        let { before = '', after = '' } = passage;
        // Keep short rulings intact on a pin, even when the match starts the sentence.
        if (target.classList.contains('desk-result') || before.length + after.length > 100) {
            if (before.length > 50) before = '… ' + (before.match(/\s(.{1,50})$/su)?.[1] || '');
            if (after.length > 50) after = (after.match(/^(.{1,50})\s/su)?.[1] || '') + '…';
        }
        excerpt.append(before, mark, after);
        target.append(excerpt);
    }

    function updateLocation(button) {
        const label = cards.locationLabel(button.dataset.ref);
        if (button.textContent !== label) button.textContent = label;
        button.hidden = !label;
    }

    function updateLocations() {
        results.querySelectorAll('.desk-location').forEach(updateLocation);
    }

    function resultLink(hit) {
        const { item, english, score, passage } = hit;
        const link = document.createElement('a');
        link.className = 'desk-result';
        link.href = item.href;
        const title = document.createElement('strong');
        title.textContent = item.name;
        const meta = document.createElement('small');
        meta.textContent = item.kind + ' · ' + (edition.value === '5e' ? '2014' : '2024');
        link.append(title, meta);
        if (item.facts) {
            const facts = document.createElement('span');
            facts.className = 'desk-facts';
            facts.textContent = item.facts;
            link.append(facts);
        }
        if (english || (item.ambiguous && item.alias)) {
            const alias = document.createElement('small');
            alias.textContent = 'Nome inglese · ' + item.alias;
            link.append(alias);
        }
        if (!english && score === 4) {
            const hint = document.createElement('small');
            hint.textContent = 'Nome simile';
            link.append(hint);
        }
        if (passage) showPassage(link, passage);
        return resultRow(link, hit);
    }

    function resultRow(link, hit) {
        const { item } = hit;
        hit.link = link;
        const row = document.createElement('div');
        row.className = 'desk-hit';
        references.set(link, hit);
        const save = pinTemplate.cloneNode(true);
        save.setAttribute('aria-label', 'Fissa ' + item.name);
        save.addEventListener('click', () => pin(item, edition.value, hit.passage));
        const location = document.createElement('button');
        location.type = 'button';
        location.className = 'desk-location';
        location.dataset.ref = item.href;
        location.addEventListener('click', () => cards.locate(item.href));
        updateLocation(location);
        const grip = dashboardGrip(item.name);
        hit.edition = edition.value;
        references.set(grip, hit);
        row.append(link, save, location, grip);
        return row;
    }

    async function fallback(text) {
        const request = pending = new AbortController();
        const params = new URLSearchParams({ q: text, edition: edition.value });
        try {
            const response = await fetch('/catalog-search?' + params, { signal: request.signal });
            if (!response.ok) throw new Error('partial');
            const data = await response.json();
            if (request.signal.aborted) return;
            renderNames(data.map(item => ({
                item,
                passage: item.excerpt_match ? {
                    before: item.excerpt_before, match: item.excerpt_match, after: item.excerpt_after,
                } : null,
            })));
            if (!data.length) searchStatus().textContent = countLabel(0);
        } catch {
            if (!request.signal.aborted) results.textContent = 'Ricerca temporaneamente non disponibile.';
        }
    }

    function fold(text) {
        return text.trim().toLowerCase().normalize('NFD').replace(/\p{M}/gu, '')
            .replace(/’/g, "'").replace(/\s+/g, ' ');
    }

    function ordered(name, words) {
        let start = 0;
        for (const word of words) {
            const index = name.indexOf(word, start);
            if (index === -1) return false;
            start = index + 1;
        }
        return true;
    }

    // At most one insertion, deletion or substitution in one word.
    function oneEdit(a, b) {
        if (a === b || a.length < 4 || b.length < 4 || Math.abs(a.length - b.length) > 1) return false;
        if (!/^\p{L}+$/u.test(a) || !/^\p{L}+$/u.test(b)) return false;
        let i = 0;
        while (i < a.length && a[i] === b[i]) i++;
        return a.slice(i + (a.length >= b.length ? 1 : 0)) ===
            b.slice(i + (b.length >= a.length ? 1 : 0));
    }

    function similar(name, words) {
        for (let i = 0; i < name.length; i++) {
            for (let j = 0; j < words.length; j++) {
                if (oneEdit(words[j], name[i]) &&
                    ordered(name.slice(0, i), words.slice(0, j)) &&
                    ordered(name.slice(i + 1), words.slice(j + 1))) return true;
            }
        }
        return false;
    }

    function rank(name, term, words) {
        if (name === term) return 0;
        if (name.startsWith(term)) return 1;
        if (!words) return Infinity;
        if (name.includes(term)) return 2;
        if (words.length === 1 && term.length < 4) return Infinity;
        const tokens = name.split(' ');
        if (words.length > 1 && ordered(tokens, words)) return 3;
        if (similar(tokens, words)) return 4;
        return Infinity;
    }

    const italian = new Intl.Collator('it');
    function matchNames(text) {
        const term = fold(text);
        const words = Array.from(term).length >= 3 ? term.split(' ') : null;
        const matches = [];
        for (const item of names.values()) {
            const current = rank(item.nameKey, term, words);
            const it = item.legacyKey ? Math.min(current, rank(item.legacyKey, term, words)) : current;
            const en = item.aliasKey ? rank(item.aliasKey, term, words) : Infinity;
            const score = Math.min(it, en);
            if (score !== Infinity) matches.push({ item, score, english: en < it });
        }
        return matches.sort((a, b) => a.score - b.score ||
            Number(a.english) - Number(b.english) ||
            italian.compare(a.item.name, b.item.name) ||
            a.item.href.localeCompare(b.item.href));
    }

    function renderNames(matches) {
        let start = 0;
        function more(size = 20, boundary = null) {
            const rows = matches.slice(start, start + size).map(resultLink);
            for (const row of rows) results.insertBefore(row, boundary);
            if (start > 0) rows[0].querySelector('a').focus();
            start += rows.length;
            visibleNames = start;
            if (start < matches.length) {
                const button = document.createElement('button');
                button.type = 'button';
                button.className = 'desk-more';
                button.textContent = 'Altri risultati';
                button.addEventListener('click', () => {
                    more(20, button);
                    button.remove();
                });
                results.insertBefore(button, boundary);
            }
        }
        more(position?.visibleNames || 20);
        if (position) rail.scrollTop = position.top;
    }

    function countLabel(total) {
        if (!total) return 'Nessun risultato';
        return total === 1 ? '1 risultato' : total + ' risultati';
    }

    function searchStatus() {
        const status = document.createElement('div');
        status.className = 'desk-progress';
        status.setAttribute('role', 'status');
        results.append(status);
        return status;
    }

    function passages(text, matches) {
        const byHref = new Map(matches.map(hit => [hit.item.href, hit]));
        const request = pending = new AbortController();
        const status = searchStatus();

        function nextButton(label, after) {
            const button = document.createElement('button');
            button.type = 'button';
            button.textContent = label;
            button.addEventListener('click', () => loadPage(after));
            status.append(' ', button);
        }

        async function loadPage(after) {
            status.textContent = byHref.size ? 'Cerco anche nel testo…' :
                'Nessun nome corrispondente. Cerco anche nel testo…';
            const params = new URLSearchParams({ q: text, edition: edition.value });
            if (after) params.set('after', after);
            try {
                const response = await fetch('/dashboard/passages?' + params, { signal: request.signal });
                if (!response.ok) throw new Error('passages');
                const data = await response.json();
                if (request.signal.aborted) return;
                for (const passage of data.items) {
                    const item = names.get(passage.href);
                    if (!item) continue;
                    const hit = byHref.get(passage.href);
                    if (hit) {
                        if (hit.passage) continue;
                        hit.passage = passage;
                        if (hit.link) showPassage(hit.link, passage);
                    } else {
                        const row = { item, passage };
                        byHref.set(passage.href, row);
                        status.before(resultLink(row));
                    }
                }
                passagePages++;
                if (position) {
                    rail.scrollTop = position.top;
                    if (data.next && passagePages < position.passagePages) return loadPage(data.next);
                    position = null;
                }
                status.textContent = countLabel(byHref.size);
                if (data.next) nextButton('Altri passaggi', data.next);
            } catch {
                if (request.signal.aborted) return;
                status.textContent = 'Ricerca nel testo non disponibile';
                nextButton('Riprova', after);
            }
        }
        loadPage();
    }

    function search() {
        pending?.abort();
        const text = query.value.trim();
        results.replaceChildren();
        const ready = desk.dataset.ready === 'true';
        partial.hidden = ready || Array.from(text).length < 3;
        visibleNames = passagePages = 0;
        syncAddress(text);
        if (!text) return;
        if (!ready) {
            if (!partial.hidden) fallback(text);
            return;
        }
        const matches = matchNames(text);
        renderNames(matches);
        if (Array.from(text).length >= 3) passages(text, matches);
        else searchStatus().textContent = countLabel(matches.length);
    }

    document.addEventListener('keydown', event => {
        if (reader.open || event.key !== '/' || event.isComposing || event.altKey || event.ctrlKey || event.metaKey ||
            event.target.isContentEditable || event.target.closest('input, textarea, select')) return;
        event.preventDefault();
        query.focus();
        query.select();
    });

    function navigate(event) {
        if (event.isComposing || event.altKey || event.metaKey || event.ctrlKey || event.shiftKey) return;
        if (event.key !== 'ArrowDown' && event.key !== 'ArrowUp') return;
        const links = Array.from(results.querySelectorAll('a'));
        const current = links.indexOf(event.target);
        if (!links.length || (current < 0 && event.target !== query)) return;
        const next = current + (event.key === 'ArrowDown' ? 1 : -1);
        if (next < -1) return;
        event.preventDefault();
        const target = next === -1 ? query : links[Math.min(next, links.length - 1)];
        target.focus({ preventScroll: true });
        target.scrollIntoView({ block: 'nearest', behavior: 'instant' });
    }

    query.addEventListener('keydown', navigate);
    results.addEventListener('keydown', navigate);
    query.removeAttribute('minlength');
    query.value = searchParams.get('q') || '';
    query.addEventListener('input', search);
    query.form.addEventListener('submit', event => {
        event.preventDefault();
        results.querySelector('a')?.click();
    });

    async function loadNames() {
        listRequest?.abort();
        const request = listRequest = new AbortController();
        names.clear();
        offline.hidden = true;
        desk.dataset.ready = 'false';
        search();
        try {
            const response = await fetch('/dashboard/names?edition=' + edition.value,
                { signal: request.signal });
            if (!response.ok) throw new Error('catalog');
            const data = await response.json();
            if (request.signal.aborted) return;
            // Fold each short title once. Neither token arrays nor passage text
            // belong in the local index.
            const firstByLabel = new Map();
            for (const item of data.items) {
                item.nameKey = fold(item.name);
                item.aliasKey = item.alias ? fold(item.alias) : '';
                if (item.legacyTitle) item.legacyKey = fold(item.legacyTitle);
                const label = [item.nameKey, item.kind, item.facts].join('\0');
                const first = firstByLabel.get(label);
                if (first) first.ambiguous = item.ambiguous = true;
                else firstByLabel.set(label, item);
                names.set(item.href, item);
            }
            desk.dataset.ready = 'true';
            search();
        } catch {
            if (request.signal.aborted) return;
            offline.hidden = false;
        }
    }

    function selectEdition() {
        const requested = searchParams.get('edition') || initialEdition;
        let saved;
        try { saved = localStorage.getItem('desk.edition'); } catch { /* private browsing */ }
        edition.value = [requested, saved].find(value => value === '5e' || value === '5.5e') || '5.5e';
    }

    function saveEdition() {
        try { localStorage.setItem('desk.edition', edition.value); } catch { /* session only */ }
    }

    offline.querySelector('button').addEventListener('click', loadNames);
    dashboardReader(reader, {
        bindEntryLinks,
        pinTemplate,
        record: cards.record,
        saveEntry({ ref, at, resultAt }, name, area) {
            const item = names.get(ref) || { href: ref, name };
            const edition = ref.split('/')[3];
            const pinAt = resultAt || at;
            const passage = pinAt ? { at: pinAt } : undefined;
            if (area === 'drawer') cards.move({ item, edition, passage }, { area });
            else pin(item, edition, passage);
        },
        sourceFor(link) {
            const trigger = document.activeElement === query ? query : link;
            const resultAt = references.get(link)?.passage?.at;
            const cardRef = link.closest('.desk-card')?.dataset.ref;
            return { trigger, resultAt, cardRef };
        },
        afterClose(trigger) {
            (trigger?.isConnected ? trigger : query).focus({ preventScroll: true });
        },
    });
    selectEdition();
    saveEdition();
    edition.addEventListener('change', saveEdition);
    edition.addEventListener('change', loadNames);
    loadNames();
})();
