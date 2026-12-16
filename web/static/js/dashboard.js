// The dashboard is loaded only on the homepage. Prose stays on the server.
(() => {
    'use strict';

    const desk = document.querySelector('.desk');
    const edition = document.querySelector('#landing-search-edition');
    const count = document.querySelector('#desk-count');
    let names = [];
    let listRequest;

    async function loadNames() {
        listRequest?.abort();
        const request = listRequest = new AbortController();
        names = [];
        desk.dataset.ready = 'false';
        count.textContent = 'Caricamento…';
        try {
            const response = await fetch('/dashboard/names?edition=' + edition.value,
                { signal: request.signal });
            if (!response.ok) throw new Error('catalog');
            const data = await response.json();
            if (request.signal.aborted) return;
            names = data.items;
            count.textContent = names.length === 1 ? '1 voce' : names.length + ' voci';
            desk.dataset.ready = 'true';
        } catch {
            if (request.signal.aborted) return;
            count.textContent = 'Indice non disponibile';
        }
    }

    edition.addEventListener('change', loadNames);
    loadNames();
})();
