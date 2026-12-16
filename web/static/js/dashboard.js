// The dashboard is loaded only on the homepage. Prose stays on the server.
(() => {
    'use strict';

    const desk = document.querySelector('.desk');
    const edition = document.querySelector('#landing-search-edition');
    const query = document.querySelector('#landing-search-query');
    const partial = document.querySelector('#desk-partial');
    const offline = document.querySelector('#desk-offline');
    const count = document.querySelector('#desk-count');
    let names = [];
    let listRequest;

    const results = document.querySelector('#landing-search-results');
    let pending;

    function resultLink({ item, english }) {
        const link = document.createElement('a');
        link.className = 'desk-result';
        link.href = item.href;
        const title = document.createElement('strong');
        title.textContent = item.name;
        link.append(title);
        if (english) {
            const hint = document.createElement('small');
            hint.textContent = 'Nome inglese · ' + item.alias;
            link.append(hint);
        }
        return link;
    }

    async function fallback(text) {
        const request = pending = new AbortController();
        const params = new URLSearchParams({ q: text, edition: edition.value });
        try {
            const response = await fetch('/catalog-search?' + params, { signal: request.signal });
            if (!response.ok) throw new Error('partial');
            const data = await response.json();
            if (!request.signal.aborted) renderCatalogSearchResults(results, data, edition.value);
        } catch {
            if (!request.signal.aborted) results.textContent = 'Ricerca temporaneamente non disponibile.';
        }
    }

    function fold(text) {
        return text.trim().toLowerCase().normalize('NFD').replace(/\p{M}/gu, '')
            .replace(/’/g, "'").replace(/\s+/g, ' ');
    }

    function search() {
        pending?.abort();
        const text = query.value.trim();
        results.replaceChildren();
        const ready = desk.dataset.ready === 'true';
        partial.hidden = ready || Array.from(text).length < 3;
        saveCatalogSearchState(query, results, edition.value, text);
        if (!text) return;
        if (!ready) {
            if (!partial.hidden) fallback(text);
            return;
        }
        const term = fold(text);
        const prefixes = Array.from(term).length < 3;
        const matches = [];
        const accepts = name => prefixes ? name.startsWith(term) : name.includes(term);
        for (const item of names) {
            if (accepts(fold(item.name))) matches.push({ item });
            else if (item.alias && accepts(fold(item.alias))) matches.push({ item, english: true });
        }
        results.replaceChildren(...matches.map(resultLink));
    }

    query.removeAttribute('minlength');
    query.value = new URLSearchParams(location.search).get('q') || '';
    query.addEventListener('input', search);
    query.form.addEventListener('submit', event => {
        event.preventDefault();
        results.querySelector('a')?.click();
    });

    async function loadNames() {
        listRequest?.abort();
        const request = listRequest = new AbortController();
        names = [];
        offline.hidden = true;
        desk.dataset.ready = 'false';
        count.textContent = 'Caricamento…';
        search();
        try {
            const response = await fetch('/dashboard/names?edition=' + edition.value,
                { signal: request.signal });
            if (!response.ok) throw new Error('catalog');
            const data = await response.json();
            if (request.signal.aborted) return;
            names = data.items;
            count.textContent = names.length === 1 ? '1 voce' : names.length + ' voci';
            desk.dataset.ready = 'true';
            search();
        } catch {
            if (request.signal.aborted) return;
            count.textContent = '';
            offline.hidden = false;
        }
    }

    function selectEdition() {
        const requested = new URLSearchParams(location.search).get('edition');
        let saved;
        try { saved = localStorage.getItem('desk.edition'); } catch { /* private browsing */ }
        edition.value = [requested, saved].find(value => value === '5e' || value === '5.5e') || '5.5e';
    }

    function saveEdition() {
        try { localStorage.setItem('desk.edition', edition.value); } catch { /* session only */ }
    }

    offline.querySelector('button').addEventListener('click', loadNames);
    selectEdition();
    saveEdition();
    edition.addEventListener('change', saveEdition);
    edition.addEventListener('change', loadNames);
    loadNames();
})();
