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
    const cards = dashboardCards(desk, dismissCardPreview, showPassage, updateLocations);
    const { pin, isPinned } = cards;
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
    const isDrop = dashboardDrag(desk, cards, references, dismiss);
    let inspection;
    let leaveTimer;
    let returningFocus = false;

    function closePreview({ trigger, parent } = inspection) {
        dismiss(parent);
        returningFocus = true;
        trigger.focus({ preventScroll: true });
        returningFocus = false;
    }

    function lastPreviewLink(layer) {
        // Related links can arrive after the preview has opened.
        const links = layer.panel.querySelectorAll('a[href]');
        return links[links.length - 1];
    }

    document.addEventListener('keydown', event => {
        if (!inspection || event.isComposing) return;
        if (event.key === 'Escape') {
            event.preventDefault();
            closePreview();
            return;
        }
        if (event.key !== 'Tab') return;
        const first = inspection.panel.querySelector('button');
        if (!event.shiftKey && event.target === inspection.trigger) {
            event.preventDefault();
            first.focus();
        } else if (event.shiftKey && event.target === first) {
            event.preventDefault();
            closePreview();
        } else if (!event.shiftKey && event.target === lastPreviewLink(inspection)) {
            // Let Tab resume after the source, skipping parents with no links left.
            let layer = inspection;
            while (layer.parent && layer.trigger === lastPreviewLink(layer.parent)) layer = layer.parent;
            closePreview(layer);
        }
    });

    document.addEventListener('keydown', event => {
        if (event.key !== 'Enter' || !event.shiftKey || event.isComposing ||
            event.altKey || event.metaKey || event.ctrlKey) return;
        if (event.target === query) {
            event.preventDefault();
            results.querySelector('.desk-pin')?.click();
            return;
        }
        const layer = inspection && (inspection.trigger === event.target || inspection.panel.contains(event.target))
            ? inspection : null;
        const hit = layer?.hit || references.get(event.target);
        if (!hit) return;
        event.preventDefault();
        pin(hit.item, hit.edition || edition.value, layer?.passage || hit.passage);
    });

    function leavePreview() {
        clearTimeout(leaveTimer);
        leaveTimer = setTimeout(() => {
            if (!inspection) return;
            let layer = inspection;
            while (layer && ![layer.panel, layer.trigger].some(el => el.matches(':hover, :focus-within'))) {
                layer = layer.parent;
            }
            dismiss(layer);
        }, 170);
    }

    function dismissCardPreview(card) {
        let root = inspection;
        while (root?.parent) root = root.parent;
        if (!card || (root && card.contains(root.trigger))) dismiss();
    }

    function dismiss(keep) {
        while (inspection && inspection !== keep) {
            const { trigger, panel, controller, parent } = inspection;
            controller.abort();
            trigger.removeAttribute('aria-expanded');
            panel.remove();
            inspection = parent;
        }
    }

    function bindReference(link, hit, hoverArea = link) {
        references.set(link, hit);
        link.addEventListener('focus', () => inspect(link, hit));
        link.addEventListener('pointerenter', event => {
            if (event.pointerType === 'mouse' && !isDrop(event)) inspect(link, hit);
        });
        hoverArea.addEventListener('pointerleave', leavePreview);
    }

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
            if (item) bindReference(link, { item, edition: sourceEdition });
        }
    }

    function relatedLinks(body, passage, sourceEdition) {
        for (const reference of passage.links || []) {
            const item = linkedItem(reference.href, reference.name, sourceEdition);
            if (!item) continue;
            const link = document.createElement('a');
            link.textContent = item.name;
            link.href = item.href;
            bindReference(link, { item, edition: sourceEdition });
            body.append(link);
        }
    }

    async function inspect(trigger, hit) {
        clearTimeout(leaveTimer);
        if (returningFocus || desk.classList.contains('desk-moving') || inspection?.trigger === trigger) return;
        let parent = inspection;
        while (parent && !parent.panel.contains(trigger)) parent = parent.parent;
        dismiss(parent);
        const { item } = hit;
        const panel = document.createElement('section');
        panel.className = 'desk-preview';
        panel.setAttribute('aria-label', 'Anteprima di ' + item.name);
        trigger.setAttribute('aria-expanded', 'true');
        const controller = new AbortController();
        const layer = inspection = { trigger, panel, hit, controller, parent };

        const head = document.createElement('div');
        head.className = 'desk-preview-head';
        const caption = document.createElement('small');
        caption.textContent = 'Anteprima';
        const title = document.createElement('h2');
        const open = document.createElement('a');
        open.textContent = item.name;
        open.href = item.href;
        title.append(open);
        const facts = document.createElement('div');
        facts.textContent = item.facts || item.kind;
        const body = document.createElement('div');
        body.className = 'desk-preview-text';
        const close = document.createElement('button');
        close.type = 'button';
        close.textContent = '×';
        close.className = 'desk-preview-close';
        close.setAttribute('aria-label', 'Chiudi anteprima');
        close.addEventListener('click', () => closePreview(layer));
        const save = pinTemplate.cloneNode(true);
        save.setAttribute('aria-keyshortcuts', 'Shift+Enter');
        save.addEventListener('click', () => pin(item, hit.edition || edition.value, layer.passage));
        head.append(caption, save, close);
        panel.append(head, title, facts, body);
        panel.addEventListener('pointerenter', () => clearTimeout(leaveTimer));
        panel.addEventListener('pointerleave', leavePreview);
        (reader.open ? reader : desk).append(panel);

        const box = (trigger.closest('.desk-hit') || trigger).getBoundingClientRect();
        const rightEdge = innerWidth - panel.offsetWidth - 8;
        const beside = results.contains(trigger) && desk.querySelector('.desk-card') ? rightEdge : box.right + 8;
        panel.style.left = Math.max(8, Math.min(beside, rightEdge)) + 'px';
        panel.style.top = Math.max(8, Math.min(box.top, innerHeight * 0.45)) + 'px';

        if (hit.passage) {
            layer.passage = hit.passage;
            showPassage(body, hit.passage);
            relatedLinks(body, hit.passage, hit.edition || edition.value);
            return;
        }

        try {
            const params = new URLSearchParams({ ref: item.href });
            const response = await fetch('/dashboard/preview?' + params, { signal: controller.signal });
            if (!response.ok) throw new Error('excerpt');
            const passage = await response.json();
            if (controller.signal.aborted) return;
            if (!item.kind) {
                item.kind = passage.kind;
                item.facts = passage.facts;
                facts.textContent = item.facts || item.kind || '';
            }
            layer.passage = passage;
            body.textContent = [passage.before, passage.match, passage.after].join('');
            relatedLinks(body, passage, hit.edition || edition.value);
        } catch {
            if (!controller.signal.aborted) body.textContent = 'Anteprima non disponibile';
        }
    }

    function passageExcerpt(passage, brief = false) {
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
        if (brief) {
            if (before.length > 50) before = '… ' + (before.match(/\s(.{1,50})$/su)?.[1] || '');
            if (after.length > 50) after = (after.match(/^(.{1,50})\s/su)?.[1] || '') + '…';
        }
        excerpt.append(before, mark, after);
        return excerpt;
    }

    function showPassage(link, passage) {
        const context = (passage.before?.length || 0) + (passage.after?.length || 0);
        const brief = link.classList.contains('desk-result') ||
            (link.classList.contains('desk-card-compact') && context > 100);
        link.append(passageExcerpt(passage, brief));
        if (inspection?.hit.link === link) {
            inspection.controller.abort();
            inspection.passage = passage;
            const body = inspection.panel.querySelector('.desk-preview-text');
            body.replaceChildren(passageExcerpt(passage));
            relatedLinks(body, passage, inspection.hit.edition || edition.value);
        }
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
        bindReference(link, hit, row);
        const save = pinTemplate.cloneNode(true);
        save.setAttribute('aria-label', 'Fissa ' + item.name);
        save.addEventListener('click', () => pin(item, edition.value, hit.passage));
        const preview = document.createElement('button');
        preview.type = 'button';
        preview.className = 'desk-inspect';
        preview.textContent = 'Anteprima';
        preview.setAttribute('aria-label', 'Anteprima di ' + item.name);
        preview.addEventListener('click', () => inspect(preview, hit));
        const location = document.createElement('button');
        location.type = 'button';
        location.className = 'desk-location';
        location.dataset.ref = item.href;
        location.addEventListener('click', () => cards.locate(item.href));
        updateLocation(location);
        const grip = dashboardGrip(item.name);
        hit.edition = edition.value;
        references.set(grip, hit);
        row.append(link, save, preview, location, grip);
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
        dismiss();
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
    query.addEventListener('focus', () => dismiss());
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
        isPinned,
        pinEntry({ ref, at }, name) {
            const item = names.get(ref) || { href: ref, name };
            pin(item, ref.split('/')[3], at ? { at } : undefined);
        },
        beforeOpen(link) {
            let layer = inspection;
            while (layer?.parent) layer = layer.parent;
            const trigger = link?.closest('.desk-preview') ? layer?.trigger :
                document.activeElement === query ? query : link;
            const at = references.get(link)?.passage?.at || link?.dataset.at ||
                (inspection?.panel.contains(link) && link?.closest('h2') ? inspection.passage?.at : undefined);
            dismiss();
            const card = link?.closest('.desk-card');
            return { trigger, at, card: card && cards.record(card.dataset.ref) };
        },
        beforeClose() {
            dismiss();
            returningFocus = true;
        },
        afterClose(trigger) {
            (trigger?.isConnected ? trigger : query).focus({ preventScroll: true });
            returningFocus = false;
        },
    });
    selectEdition();
    saveEdition();
    edition.addEventListener('change', saveEdition);
    edition.addEventListener('change', loadNames);
    loadNames();
})();
