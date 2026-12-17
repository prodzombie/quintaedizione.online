// Pins are independent of the current search. A card holds only its own reference.
function dashboardCards(desk, dismiss, showPassage, bindEntryLinks, onChange) {
    'use strict';
    const row = desk.querySelector('.desk-cards');
    const pins = new Map();
    const template = desk.querySelector('#desk-card-template');

    const drawer = desk.querySelector('.desk-drawer');
    const storage = new Map();

    const workspaceKey = 'desk.workspace';
    let restoring = false;

    function storageWarning() {
        desk.querySelector('#desk-unsaved').hidden = false;
    }

    function savedReference({ item, edition, passage }) {
        return { href: item.href, title: item.name, edition, at: passage?.at };
    }

    function persist() {
        if (restoring) return;
        onChange();
        const workspace = {
            version: 1,
            row: Array.from(row.children, node => savedReference(pins.get(node.dataset.ref))),
            drawer: Array.from(storage.values(), savedReference),
        };
        try {
            localStorage.setItem(workspaceKey, JSON.stringify(workspace));
        } catch { storageWarning(); }
    }

    function restoreWorkspace() {
        let saved;
        try {
            saved = JSON.parse(localStorage.getItem(workspaceKey));
        } catch {
            storageWarning();
            return;
        }
        if (saved?.version !== 1 || !Array.isArray(saved.row) || !Array.isArray(saved.drawer)) return;
        restoring = true;
        function read(record) {
            const { href, title, edition, at } = record || {};
            if (typeof href !== 'string' || typeof title !== 'string' || !title ||
                !['5e', '5.5e'].includes(edition) || !/^\/(catalog|srd)\/[\w-]+\/(5e|5\.5e)\/[^/\\?#]+(?:\?class_slug=[^&#]+)?$/.test(href) ||
                href.split('/')[3] !== edition || pins.has(href) || storage.has(href)) return;
            return { item: { href, name: title }, edition, passage: typeof at === 'string' && at ? { at } : undefined };
        }
        for (const record of saved.row) {
            const pinData = read(record);
            if (pinData) pin(pinData.item, pinData.edition, pinData.passage);
        }
        for (const record of saved.drawer) {
            const pinData = read(record);
            if (pinData) putAway(pinData);
        }
        restoring = false;
    }

    function describeDrawer() {
        drawer.querySelector('.desk-drawer-count').textContent = 'Cassetto (' + storage.size + ')';
        drawer.querySelector('.desk-drawer-items').textContent = Array.from(storage.values(),
            record => record.item.name + ' · ' + (record.edition === '5e' ? '2014' : '2024')).join('    /    ');
    }

    function putAway(record) {
        const { item, edition } = record;
        const li = document.createElement('li');
        storage.set(item.href, { ...record, li });
        const label = document.createElement('span');
        label.textContent = item.name + ' · ' + (edition === '5e' ? '2014' : '2024');
        const restore = document.createElement('button');
        restore.type = 'button';
        restore.setAttribute('aria-label', 'Ripristina ' + item.name);
        restore.textContent = 'Ripristina';
        restore.addEventListener('click', () => {
            pin(item, edition);
        });
        const close = document.createElement('button');
        close.type = 'button';
        close.setAttribute('aria-label', 'Chiudi ' + item.name);
        close.title = 'Chiudi';
        close.textContent = '×';
        close.addEventListener('click', () => {
            const neighbor = li.nextElementSibling || li.previousElementSibling;
            storage.delete(item.href);
            li.remove();
            describeDrawer();
            persist();
            (neighbor?.querySelector('button') || document.querySelector('#landing-search-query')).focus();
        });
        li.append(label, restore, close);
        drawer.querySelector('ul').append(li);
        describeDrawer();
    }

    function stash(state) {
        const { item, edition, passage, toggle, reading } = state;
        const offset = toggle.getAttribute('aria-expanded') === 'true' ? reading.scrollTop : state.offset;
        putAway({ item, edition, passage, offset });
        removePin(state);
    }

    async function refresh(state) {
        const { item, edition, passage, card, toggle, compact } = state;
        const params = new URLSearchParams({ ref: item.href });
        if (passage?.at) params.set('at', passage.at);
        const request = state.refresh = new AbortController();
        toggle.disabled = true;
        try {
            const response = await fetch('/dashboard/preview?' + params, { signal: request.signal });
            if (!response.ok && response.status !== 410) throw new Error('preview');
            const preview = await response.json();
            if (request.signal.aborted) return;
            item.kind = preview.kind;
            item.facts = preview.facts;
            card.querySelector('small').textContent = [item.kind, edition === '5e' ? '2014' : '2024'].filter(Boolean).join(' · ');
            compact.querySelector('.desk-card-facts').textContent = item.facts || '';
            if (passage?.at && (preview.available === false || preview.at !== passage.at)) {
                compact.append('Passaggio non più disponibile');
                toggle.hidden = true;
                return;
            }
            if (passage?.at) {
                state.passage = preview;
                showPassage(compact, preview);
            }
        } catch {
            if (request.signal.aborted) return;
            const error = document.createElement('div');
            error.setAttribute('role', 'alert');
            const retry = document.createElement('button');
            retry.type = 'button';
            retry.textContent = 'Riprova';
            retry.addEventListener('click', () => {
                error.remove();
                refresh(state);
            });
            error.append('Dati non disponibili ', retry);
            compact.append(error);
        } finally {
            toggle.disabled = false;
        }
    }

    async function expand(state) {
        const { item, passage, toggle, reading } = state;
        const params = new URLSearchParams({ ref: item.href });
        if (passage?.at) params.set('at', passage.at);
        toggle.setAttribute('aria-disabled', 'true');
        toggle.textContent = 'Caricamento…';
        reading.querySelector('[role="alert"]')?.remove();
        try {
            if (state.html === undefined) {
                const request = state.request = new AbortController();
                const response = await fetch('/dashboard/entry?' + params, { signal: request.signal });
                if (!response.ok) throw new Error('entry');
                const html = await response.text();
                if (request.signal.aborted) return;
                state.html = html;
            }
        } catch {
            if (state.request?.signal.aborted) return;
            const error = document.createElement('div');
            error.setAttribute('role', 'alert');
            error.textContent = 'Voce completa non disponibile';
            reading.append(error);
            toggle.textContent = 'Riprova';
            toggle.removeAttribute('aria-disabled');
            return;
        }
        const entry = document.createElement('div');
        entry.className = 'desk-card-entry';
        // Same-origin fragment rendered by the site's escaped reference templates.
        entry.innerHTML = state.html;
        bindEntryLinks(entry, state.edition);
        reading.replaceChildren(entry);
        const target = entry.querySelector('[data-passage]');
        if (state.offset !== undefined) reading.scrollTop = state.offset;
        else if (target) reading.scrollTop = target.getBoundingClientRect().top - reading.getBoundingClientRect().top - 12;
        toggle.removeAttribute('aria-disabled');
        toggle.textContent = 'Riduci';
        toggle.setAttribute('aria-expanded', 'true');
        if (state.card.matches(':focus-within')) reveal(state.card);
    }

    const narrow = matchMedia('(max-width: 640px)');
    const switcher = desk.querySelector('.desk-switch');
    const [previous, next] = switcher.querySelectorAll('button');
    let current;

    function select(card) {
        current = card;
        switcher.hidden = !narrow.matches || row.childElementCount < 2;
        if (switcher.hidden) return;
        previous.disabled = !card.previousElementSibling;
        next.disabled = !card.nextElementSibling;
        const index = Array.prototype.indexOf.call(row.children, card);
        switcher.querySelector('span').textContent = (index + 1) + ' / ' + row.childElementCount;
    }

    function reveal(card) {
        if (narrow.matches) {
            row.scrollLeft = card.offsetLeft - row.firstElementChild.offsetLeft;
        } else {
            card.scrollIntoView({ block: 'nearest', inline: 'nearest', behavior: 'instant' });
        }
    }

    previous.addEventListener('click', () => focusPin(current.previousElementSibling));
    next.addEventListener('click', () => focusPin(current.nextElementSibling));
    row.addEventListener('focusin', event => select(event.target.closest('.desk-card')));
    row.addEventListener('scroll', () => {
        if (!narrow.matches || switcher.hidden) return;
        const step = row.children[1].offsetLeft - row.firstElementChild.offsetLeft;
        const visible = row.children[Math.round(row.scrollLeft / step)];
        if (visible && visible !== current) select(visible);
    });
    const sizes = new ResizeObserver(() => {
        onChange();
        const focused = row.querySelector('.desk-card:focus-within');
        if (focused) reveal(focused);
    });
    sizes.observe(row);
    narrow.addEventListener('change', () => {
        select(row.querySelector('.desk-card:focus-within') || current);
        if (current) reveal(current);
    });

    function updateOrder() {
        select(row.contains(current) ? current : row.firstElementChild);
        persist();
    }

    function removePin(state) {
        const { item, card } = state;
        const neighbor = card.nextElementSibling || card.previousElementSibling;
        dismiss(card);
        state.request?.abort();
        state.refresh?.abort();
        state.html = undefined;
        sizes.unobserve(card);
        card.remove();
        pins.delete(item.href);
        updateOrder();
        (neighbor || document.querySelector('#landing-search-query')).focus();
    }

    function focusPin(card) {
        select(card);
        card.focus({ preventScroll: true });
        reveal(card);
    }

    function columnOf(card) {
        const step = card.getBoundingClientRect().width + parseFloat(getComputedStyle(row).columnGap);
        return Math.round((card.offsetLeft - row.firstElementChild.offsetLeft) / step);
    }

    function locationLabel(href) {
        if (storage.has(href)) return 'Nel cassetto';
        const state = pins.get(href);
        if (!state) return '';
        return (narrow.matches ? 'Scheda ' : 'Colonna ') + (columnOf(state.card) + 1);
    }

    function locate(href) {
        dismiss();
        const stored = storage.get(href);
        if (stored) {
            drawer.open = true;
            stored.li.querySelector('button').focus();
        } else {
            focusPin(pins.get(href).card);
        }
    }

    function pin(item, edition, passage, offset) {
        if (!restoring) dismiss();
        const stored = storage.get(item.href);
        if (stored) {
            storage.delete(item.href);
            stored.li.remove();
            describeDrawer();
            ({ item, edition, passage, offset } = stored);
        }
        const existing = pins.get(item.href);
        if (existing) {
            focusPin(existing.card);
            return;
        }
        const card = template.content.firstElementChild.cloneNode(true);
        card.dataset.ref = item.href;
        card.setAttribute('aria-label', item.name);
        card.querySelector('h2').textContent = item.name;
        card.querySelector('small').textContent = [item.kind, edition === '5e' ? '2014' : '2024'].filter(Boolean).join(' · ');
        card.querySelector('.desk-card-facts').textContent = item.facts || '';
        card.querySelector('.desk-card-actions a').href = item.href;
        if (passage && item.kind) showPassage(card.querySelector('.desk-card-compact'), passage);
        const toggle = card.querySelector('.desk-expand');
        const reading = card.querySelector('.desk-card-reading');
        const compact = card.querySelector('.desk-card-compact');
        const state = { item, edition, passage, offset, card, toggle, reading, compact };
        if (!item.kind) refresh(state);
        toggle.setAttribute('aria-expanded', 'false');
        toggle.addEventListener('click', () => {
            if (toggle.getAttribute('aria-disabled') === 'true') return;
            toggle.focus({ preventScroll: true });
            if (toggle.getAttribute('aria-expanded') === 'false') {
                expand(state);
                return;
            }
            state.offset = reading.scrollTop;
            reading.replaceChildren(compact);
            reading.scrollTop = 0;
            toggle.textContent = 'Espandi';
            toggle.setAttribute('aria-expanded', 'false');
            reveal(card);
        });
        card.querySelector('.desk-stash').addEventListener('click', () => stash(state));
        card.querySelector('.desk-card-close').addEventListener('click', () => removePin(state));
        pins.set(item.href, state);
        row.append(card);
        sizes.observe(card);
        updateOrder();
        if (!restoring) focusPin(card);
    }

    restoreWorkspace();
    return { pin, locationLabel, locate };
}
