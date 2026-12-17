function dashboardGrip(name) {
    const grip = document.createElement('button');
    grip.type = 'button';
    grip.className = 'desk-grip';
    grip.title = 'Sposta ' + name;
    grip.setAttribute('aria-label', grip.title);
    grip.setAttribute('aria-describedby', 'desk-move-help');
    return grip;
}

function dashboardDrag(desk, cards, references, dismiss) {
    'use strict';
    const status = desk.querySelector('#desk-move-status');
    const drawer = desk.querySelector('.desk-drawer');
    const sidebar = desk.querySelector('.desk-sidebar');
    const row = desk.querySelector('.desk-cards');
    let move, pointer;

    function start(grip) {
        dismiss();
        const hit = references.get(grip) || cards.record(grip.closest('[data-ref]').dataset.ref);
        const columns = cards.columns().map((items, column) => ({ area: 'table', column, items }));
        const stored = { area: 'drawer', items: Array.from(drawer.querySelectorAll('li')) };
        const zones = [...columns, stored];
        const record = cards.record(hit.item.href);
        const node = record?.card || record?.li;
        if (!references.has(grip)) {
            const label = record.card ? 'Rimuovi dal tavolo' : 'Rimuovi dal cassetto';
            zones.unshift({ area: 'remove', label, items: [] });
            sidebar.dataset.remove = label;
        }
        const zone = zones.find(z => z.items.includes(node)) || columns[0];
        const index = node ? zone.items.indexOf(node) : zone.items.length;
        if (node) zone.items.splice(index, 1);
        move = { grip, hit, zones, columns, stored, zone, index };
        desk.classList.add('desk-moving');
        if (!pointer) {
            status.classList.remove('sr-only');
            describe();
        }
    }

    function destination() {
        const { zone, index } = move;
        if (zone.area === 'remove') return zone.label;
        const label = zone.area === 'table' ? 'Colonna ' + (zone.column + 1) : 'Cassetto';
        return label + ' · Posizione ' + (index + 1);
    }

    function describe() {
        sidebar.classList.toggle('desk-removing', move.zone?.area === 'remove');
        drawer.classList.toggle('desk-receiving', move.zone === move.stored);
        status.textContent = move.hit.item.name + (move.zone ? ' · ' + destination() : '') +
            (pointer ? '' : ' · Invio per confermare, Esc per annullare');
    }

    function finish(confirm) {
        if (pointer) {
            const { grip, id } = pointer;
            pointer = null;
            if (grip.hasPointerCapture(id)) grip.releasePointerCapture(id);
        }
        if (!move) return;
        const { grip, hit, zone, index } = move;
        desk.classList.remove('desk-moving');
        drawer.classList.remove('desk-receiving');
        sidebar.classList.remove('desk-removing');
        delete sidebar.dataset.remove;
        status.classList.add('sr-only');
        if (confirm && zone) {
            cards.move(hit, { area: zone.area, column: zone.column, before: zone.items[index] });
            status.textContent = hit.item.name + ' · ' + (zone.area === 'remove' ? 'Rimossa' : destination());
        } else {
            grip.focus();
            status.textContent = 'Spostamento annullato';
        }
        move = null;
    }

    // Pointer capture keeps events on the handle. Hit-test the actual point
    // independently, using the same ordered destinations as the keyboard.
    function pointAt(x, y) {
        const under = document.elementFromPoint(x, y);
        let zone;
        if (drawer.contains(under)) {
            zone = move.stored;
        } else if (sidebar.contains(under)) {
            zone = move.zones.find(z => z.area === 'remove');
        } else if (under?.closest('.desk-table')) {
            const style = getComputedStyle(row);
            const box = row.firstElementChild ? row.getBoundingClientRect() : desk.querySelector('.desk-empty').getBoundingClientRect();
            const gap = parseFloat(style.columnGap);
            const padding = parseFloat(style.paddingLeft);
            const step = (box.width - 2 * padding + gap) / Number(style.getPropertyValue('--columns'));
            const column = Math.floor((x - box.left + row.scrollLeft - padding + gap / 2) / step);
            zone = move.columns[Math.min(move.columns.length - 1, Math.max(0, column))];
        }
        let index = 0;
        if (zone) {
            index = zone.items.length;
            if (!under.closest('.desk-drawer summary')) {
                const next = zone.items.findIndex(node => {
                    const box = node.getBoundingClientRect();
                    return y < box.top + box.height / 2;
                });
                if (next >= 0) index = next;
            }
        }
        move.zone = zone;
        move.index = index;
        describe();
    }

    desk.addEventListener('pointerdown', event => {
        const grip = event.target.closest('.desk-grip');
        if (move || pointer || !grip || !event.isPrimary || event.button !== 0) return;
        event.preventDefault();
        grip.setPointerCapture(event.pointerId);
        pointer = { grip, id: event.pointerId, x: event.clientX, y: event.clientY };
    });
    desk.addEventListener('pointermove', event => {
        if (event.pointerId !== pointer?.id) return;
        if (!move) {
            if (Math.hypot(event.clientX - pointer.x, event.clientY - pointer.y) < 6) return;
            start(pointer.grip);
        }
        pointAt(event.clientX, event.clientY);
    });
    desk.addEventListener('pointerup', event => {
        if (event.pointerId !== pointer?.id) return;
        if (move) pointAt(event.clientX, event.clientY);
        finish(true);
    });
    for (const type of ['pointercancel', 'lostpointercapture']) {
        document.addEventListener(type, event => {
            if (event.pointerId === pointer?.id) finish(false);
        });
    }
    window.addEventListener('blur', () => finish(false));

    document.addEventListener('keydown', event => {
        if (event.isComposing) return;
        if (!move) {
            if (pointer || event.key !== ' ' || !event.target.matches('.desk-grip')) return;
            event.preventDefault();
            start(event.target);
            return;
        }
        event.stopImmediatePropagation();
        if (event.key === 'Tab') return finish(false);
        event.preventDefault();
        if (event.key === 'Escape') return finish(false);
        if (pointer) return;
        if (event.key === 'Enter') return finish(true);
        const { zones, zone, stored } = move;
        const current = zones.indexOf(zone);
        if (event.key === 'ArrowLeft' && current > 0) move.zone = zones[current - 1];
        if (event.key === 'ArrowRight' && current + 1 < zones.length) move.zone = zones[current + 1];
        if (event.key === 'ArrowUp') {
            if (zone === stored && !move.index) move.zone = zones[current - 1];
            else move.index--;
        }
        if (event.key === 'ArrowDown') {
            if (move.index === zone.items.length) move.zone = stored;
            else move.index++;
        }
        if (zone !== stored && move.zone === stored) move.index = stored.items.length;
        move.index = Math.min(move.zone.items.length, Math.max(0, move.index));
        describe();
    }, true);
}
