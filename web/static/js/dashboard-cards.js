// Pins are independent of the current search. A card holds only its own reference.
function dashboardCards(desk, dismiss, showPassage) {
    'use strict';
    const row = desk.querySelector('.desk-cards');
    const pins = new Map();
    const template = desk.querySelector('#desk-card-template');

    async function expand(state) {
        const { item, passage, toggle, reading } = state;
        const params = new URLSearchParams({ ref: item.href });
        if (passage?.at) params.set('at', passage.at);
        toggle.disabled = true;
        toggle.textContent = 'Caricamento…';
        reading.querySelector('[role="alert"]')?.remove();
        let html;
        try {
            const response = await fetch('/dashboard/entry?' + params);
            if (!response.ok) throw new Error('entry');
            html = await response.text();
        } catch {
            const error = document.createElement('div');
            error.setAttribute('role', 'alert');
            error.textContent = 'Voce completa non disponibile';
            reading.append(error);
            toggle.textContent = 'Riprova';
            toggle.disabled = false;
            return;
        }
        const entry = document.createElement('div');
        entry.className = 'desk-card-entry';
        // Same-origin fragment rendered by the site's escaped reference templates.
        entry.innerHTML = html;
        reading.replaceChildren(entry);
        const target = entry.querySelector('[data-passage]');
        if (target) reading.scrollTop = target.getBoundingClientRect().top - reading.getBoundingClientRect().top - 12;
        toggle.hidden = true;
    }

    function pin(item, edition, passage) {
        dismiss();
        const existing = pins.get(item.href);
        if (existing) {
            existing.card.focus();
            return;
        }
        const card = template.content.firstElementChild.cloneNode(true);
        card.setAttribute('aria-label', item.name);
        card.querySelector('h2').textContent = item.name;
        card.querySelector('small').textContent = item.kind + ' · ' + (edition === '5e' ? '2014' : '2024');
        card.querySelector('.desk-card-facts').textContent = item.facts || '';
        card.querySelector('.desk-card-actions a').href = item.href;
        if (passage) showPassage(card.querySelector('.desk-card-compact'), passage);
        const toggle = card.querySelector('.desk-expand');
        const reading = card.querySelector('.desk-card-reading');
        const state = { item, passage, card, toggle, reading };
        toggle.addEventListener('click', () => expand(state));
        pins.set(item.href, state);
        row.append(card);
        card.focus();
    }

    return pin;
}
