// Pins are independent of the current search. A card holds only its own reference.
function dashboardCards(desk, dismiss, showPassage) {
    'use strict';
    const row = desk.querySelector('.desk-cards');
    const pins = new Map();
    const template = desk.querySelector('#desk-card-template');

    const drawer = desk.querySelector('.desk-drawer');
    const storage = new Map();

    const workspaceKey = 'desk.workspace';
    let restoring = false;
    let canPersist = true;

    function storageWarning() {
        desk.querySelector('#desk-unsaved').hidden = false;
    }

    function savedReference({ item, edition, passage }) {
        return { href: item.href, title: item.name, edition, at: passage?.at };
    }

    function persist() {
        if (restoring || !canPersist) return;
        const workspace = {
            version: 1,
            row: Array.from(row.children, node => savedReference(pins.get(node.dataset.ref))),
            drawer: Array.from(storage.values(), savedReference),
        };
        try {
            localStorage.setItem(workspaceKey, JSON.stringify(workspace));
        } catch { storageWarning(); }
    }

    async function restoreWorkspace() {
        let saved;
        try {
            saved = JSON.parse(localStorage.getItem(workspaceKey));
        } catch {
            storageWarning();
            return;
        }
        if (saved?.version !== 1 || !Array.isArray(saved.row) || !Array.isArray(saved.drawer)) return;
        restoring = true;
        const needsMigration = [...saved.row, ...saved.drawer].some(record =>
            typeof record?.href === 'string' && record.href.startsWith('/srd/'));
        let redirects;
        if (needsMigration) {
            try {
                const response = await fetch('/dashboard/redirects');
                if (!response.ok) throw new Error('redirects');
                redirects = await response.json();
            } catch {
                // Do not overwrite the old workspace if the mapping is offline.
                storageWarning();
                canPersist = false;
            }
        }
        function read(record) {
            const { href: path, title, edition, at } = record || {};
            const href = redirects?.[path] || path;
            if (typeof href !== 'string' || typeof title !== 'string' || !title ||
                !['5e', '5.5e'].includes(edition) || !/^\/catalog\/[\w-]+\/(5e|5\.5e)\/[^/\\?#]+(?:\?class_slug=[^&#]+)?$/.test(href) ||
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
        if (needsMigration) persist();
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
        const { item, edition, passage } = state;
        putAway({ item, edition, passage });
        removePin(state);
    }

    async function refresh(state) {
        const { item, edition, passage, card, title, compact } = state;
        const params = new URLSearchParams({ ref: item.href });
        if (passage?.at) params.set('at', passage.at);
        const request = state.refresh = new AbortController();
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
                delete title.dataset.at;
                state.passage = undefined;
                persist();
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
        }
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
    new ResizeObserver(() => {
        const focused = row.querySelector('.desk-card:focus-within');
        if (focused) reveal(focused);
    }).observe(row);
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
        state.refresh?.abort();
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

    function pin(item, edition, passage) {
        if (!restoring) dismiss();
        const stored = storage.get(item.href);
        if (stored) {
            storage.delete(item.href);
            stored.li.remove();
            describeDrawer();
            ({ item, edition, passage } = stored);
        }
        const existing = pins.get(item.href);
        if (existing) {
            focusPin(existing.card);
            return;
        }
        const card = template.content.firstElementChild.cloneNode(true);
        card.dataset.ref = item.href;
        card.setAttribute('aria-label', item.name);
        const title = card.querySelector('h2 a');
        title.textContent = item.name;
        title.href = item.href;
        if (passage?.at) title.dataset.at = passage.at;
        card.querySelector('small').textContent = [item.kind, edition === '5e' ? '2014' : '2024'].filter(Boolean).join(' · ');
        card.querySelector('.desk-card-facts').textContent = item.facts || '';
        const compact = card.querySelector('.desk-card-compact');
        const state = { item, edition, passage, card, title, compact };
        if (!item.kind || (passage?.at && !passage.match)) refresh(state);
        else if (passage) showPassage(compact, passage);
        card.querySelector('.desk-stash').addEventListener('click', () => stash(state));
        card.querySelector('.desk-card-close').addEventListener('click', () => removePin(state));
        pins.set(item.href, state);
        row.append(card);
        updateOrder();
        if (!restoring) focusPin(card);
    }

    restoreWorkspace();
    return { pin, isPinned: href => pins.has(href) };
}
