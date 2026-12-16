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

    function showFallback() {
        partial.hidden = desk.dataset.ready === 'true' || Array.from(query.value.trim()).length < 3;
    }

    query.addEventListener('input', showFallback);

    async function loadNames() {
        listRequest?.abort();
        const request = listRequest = new AbortController();
        names = [];
        offline.hidden = true;
        desk.dataset.ready = 'false';
        count.textContent = 'Caricamento…';
        showFallback();
        try {
            const response = await fetch('/dashboard/names?edition=' + edition.value,
                { signal: request.signal });
            if (!response.ok) throw new Error('catalog');
            const data = await response.json();
            if (request.signal.aborted) return;
            names = data.items;
            count.textContent = names.length === 1 ? '1 voce' : names.length + ' voci';
            desk.dataset.ready = 'true';
            showFallback();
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
