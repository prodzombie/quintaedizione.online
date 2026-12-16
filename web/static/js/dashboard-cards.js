// Pins are independent of the current search. A card holds only its own reference.
function dashboardCards(desk, dismiss, showPassage) {
    'use strict';
    const row = desk.querySelector('.desk-cards');
    const pins = new Map();
    const template = desk.querySelector('#desk-card-template');

    function pin(item, edition, passage) {
        dismiss();
        const existing = pins.get(item.href);
        if (existing) {
            existing.focus();
            return;
        }
        const card = template.content.firstElementChild.cloneNode(true);
        card.setAttribute('aria-label', item.name);
        card.querySelector('h2').textContent = item.name;
        card.querySelector('small').textContent = item.kind + ' · ' + (edition === '5e' ? '2014' : '2024');
        card.querySelector('.desk-card-facts').textContent = item.facts || '';
        card.querySelector('.desk-card-actions a').href = item.href;
        if (passage) showPassage(card.querySelector('.desk-card-compact'), passage);
        pins.set(item.href, card);
        row.append(card);
        card.focus();
    }

    return pin;
}
