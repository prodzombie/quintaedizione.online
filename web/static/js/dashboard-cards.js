// Pins are independent of the current search. A card holds only its own reference.
function dashboardCards(desk, dismiss, showPassage, bindEntryLinks, onChange) {
    'use strict';
    const row = desk.querySelector('.desk-cards');
    const pins = new Map();
    const template = desk.querySelector('#desk-card-template');

    const drawer = desk.querySelector('.desk-drawer');
    const list = drawer.querySelector('ul');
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
        const save = card => savedReference(pins.get(card.dataset.ref));
        const workspace = {
            version: 2,
            drawer: Array.from(list.children, li => savedReference(storage.get(li.dataset.ref))),
        };
        if (manual()) workspace.columns = Array.from(row.children, col => Array.from(col.children, save));
        else workspace.row = Array.from(row.children, save);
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
        if (![1, 2].includes(saved?.version) || !Array.isArray(saved.drawer)) return;
        const columns = saved.version === 2 && saved.columns;
        if (columns ? !Array.isArray(columns) || !columns.every(Array.isArray) : !Array.isArray(saved.row)) return;
        restoring = true;
        function read(record) {
            const { href, title, edition, at } = record || {};
            if (typeof href !== 'string' || typeof title !== 'string' || !title ||
                !['5e', '5.5e'].includes(edition) || !/^\/(catalog|srd)\/[\w-]+\/(5e|5\.5e)\/[^/\\?#]+(?:\?class_slug=[^&#]+)?$/.test(href) ||
                href.split('/')[3] !== edition || pins.has(href) || storage.has(href)) return;
            return { item: { href, name: title }, edition, passage: typeof at === 'string' && at ? { at } : undefined };
        }
        for (const [column, records] of (columns || [saved.row]).entries()) {
            for (const record of records) {
                const data = read(record);
                if (data) pin(data.item, data.edition, data.passage, columns ? { column } : undefined);
            }
        }
        for (const record of saved.drawer) {
            const pinData = read(record);
            if (pinData) putAway(pinData);
        }
        restoring = false;
    }

    function describeDrawer() {
        drawer.querySelector('.desk-drawer-count').textContent = 'Cassetto (' + storage.size + ')';
        drawer.querySelector('.desk-drawer-items').textContent = Array.from(list.children,
            li => li.querySelector('span').textContent).join('    /    ');
    }

    function removeStored({ item, li }) {
        storage.delete(item.href);
        li.remove();
        describeDrawer();
    }

    function putAway({ item, edition, passage, offset }, before = null) {
        const li = document.createElement('li');
        li.dataset.ref = item.href;
        storage.set(item.href, { item, edition, passage, offset, li });
        const label = document.createElement('span');
        label.textContent = item.name + ' · ' + (edition === '5e' ? '2014' : '2024');
        const restore = document.createElement('button');
        restore.type = 'button';
        restore.className = 'desk-restore';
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
            removeStored({ item, li });
            persist();
            (neighbor?.querySelector('.desk-restore') || document.querySelector('#landing-search-query')).focus();
        });
        li.append(dashboardGrip(item.name), label, restore, close);
        list.insertBefore(li, before);
        describeDrawer();
    }

    function stash(state, before) {
        const { item, edition, passage, toggle, reading } = state;
        const offset = toggle.getAttribute('aria-expanded') === 'true' ? reading.scrollTop : state.offset;
        putAway({ item, edition, passage, offset }, before);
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

    function cards() {
        return Array.from(row.querySelectorAll('.desk-card'));
    }

    function select(card) {
        current = card;
        switcher.hidden = !narrow.matches || pins.size < 2;
        if (switcher.hidden) return;
        const index = cards().indexOf(card);
        previous.disabled = index === 0;
        next.disabled = index === pins.size - 1;
        switcher.querySelector('span').textContent = (index + 1) + ' / ' + pins.size;
    }

    function reveal(card) {
        if (narrow.matches) {
            row.scrollLeft = card.offsetLeft - row.querySelector('.desk-card').offsetLeft;
        } else {
            card.scrollIntoView({ block: 'nearest', inline: 'nearest', behavior: 'instant' });
        }
    }

    function navigate(step) {
        const all = cards();
        focusPin(all[all.indexOf(current) + step]);
    }
    previous.addEventListener('click', () => navigate(-1));
    next.addEventListener('click', () => navigate(1));
    row.addEventListener('focusin', event => select(event.target.closest('.desk-card')));
    row.addEventListener('scroll', () => {
        if (!narrow.matches || switcher.hidden) return;
        const all = cards();
        const step = all[1].offsetLeft - all[0].offsetLeft;
        const visible = all[Math.round(row.scrollLeft / step)];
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
        if (!pins.size) row.replaceChildren();
        select(row.contains(current) ? current : row.querySelector('.desk-card'));
        persist();
    }

    function removePin(state) {
        const { item, card } = state;
        const all = cards();
        const index = all.indexOf(card);
        const neighbor = all[index + 1] || all[index - 1];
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

    function manual() {
        return row.firstElementChild?.classList.contains('desk-column');
    }

    function columnOf(card) {
        if (manual()) return Array.prototype.indexOf.call(row.children, card.parentElement);
        if (narrow.matches) return 0;
        const step = card.getBoundingClientRect().width + parseFloat(getComputedStyle(row).columnGap);
        return Math.round((card.offsetLeft - row.firstElementChild.offsetLeft) / step);
    }

    // Capture the browser's wrapping before the first explicit placement.
    // After that, each column owns its own order, even while displayed as a carousel.
    function columns() {
        const groups = manual() ? Array.from(row.children, col => Array.from(col.children)) : [];
        if (!manual()) {
            for (const card of row.children) (groups[columnOf(card)] ??= []).push(card);
        }
        const visible = Number(getComputedStyle(row).getPropertyValue('--columns'));
        while (groups.length < visible) groups.push([]);
        return groups;
    }

    function addColumn(children = []) {
        const col = document.createElement('div');
        col.className = 'desk-column';
        col.append(...children);
        row.append(col);
        return col;
    }

    function place(card, target) {
        if (!target && !manual()) {
            row.append(card);
            return;
        }
        // Moving an element between parents can reset its nested scroll position.
        const readers = manual() ? [card.querySelector('.desk-card-reading')] : row.querySelectorAll('.desk-card-reading');
        const offsets = Array.from(readers, reader => [reader, reader.scrollTop]);
        if (!manual() && target.layout) {
            for (const group of target.layout) addColumn(group);
        }
        if (!target) {
            if (narrow.matches) {
                row.lastElementChild.append(card);
                return;
            }
            const visible = Number(getComputedStyle(row).getPropertyValue('--columns'));
            while (row.childElementCount < visible) addColumn();
            for (const col of row.children) {
                col.append(card);
                if (col.scrollHeight <= col.clientHeight) break;
            }
            return;
        }
        const { column, before } = target;
        while (row.childElementCount <= column) addColumn();
        row.children[column].insertBefore(card, before || null);
        for (const [reader, top] of offsets) reader.scrollTop = top;
    }

    function locationLabel(href) {
        if (storage.has(href)) return 'Nel cassetto';
        const state = pins.get(href);
        if (!state) return '';
        if (narrow.matches && !manual()) return 'Scheda ' + (cards().indexOf(state.card) + 1);
        return 'Colonna ' + (columnOf(state.card) + 1);
    }

    function locate(href) {
        dismiss();
        const stored = storage.get(href);
        if (stored) {
            drawer.open = true;
            stored.li.querySelector('.desk-restore').focus();
        } else {
            focusPin(pins.get(href).card);
        }
    }

    function pin(item, edition, passage, target) {
        if (!restoring) dismiss();
        let offset;
        const stored = storage.get(item.href);
        if (stored) {
            removeStored(stored);
            ({ item, edition, passage, offset } = stored);
        }
        const existing = pins.get(item.href);
        if (existing) {
            if (target) {
                // A drop between the same neighbors is still an automatic layout.
                const original = target.layout[target.column];
                const index = original.indexOf(existing.card);
                if (index < 0 || original[index + 1] !== target.before) {
                    place(existing.card, target);
                    updateOrder();
                }
            }
            focusPin(existing.card);
            return;
        }
        const card = template.content.firstElementChild.cloneNode(true);
        card.dataset.ref = item.href;
        card.setAttribute('aria-label', item.name);
        card.querySelector('.desk-card-head').prepend(dashboardGrip(item.name));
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
        place(card, target);
        sizes.observe(card);
        updateOrder();
        if (!restoring) focusPin(card);
    }

    function record(href) {
        return pins.get(href) || storage.get(href);
    }

    function move(hit, target) {
        const { item, edition, passage } = hit;
        if (target.area === 'table') return pin(item, edition, passage, target);
        const state = record(item.href);
        if (target.area === 'remove') {
            if (state.card) removePin(state);
            else {
                removeStored(state);
                persist();
            }
            document.querySelector('#landing-search-query').focus();
            return;
        }
        if (state?.card) {
            stash(state, target.before);
        } else {
            if (state) {
                list.insertBefore(state.li, target.before || null);
                describeDrawer();
            } else {
                putAway(hit, target.before);
            }
            persist();
        }
        if (drawer.open) storage.get(item.href).li.querySelector('.desk-grip').focus();
        else drawer.querySelector('summary').focus();
    }

    restoreWorkspace();
    return { pin, locationLabel, locate, columns, record, move };
}
