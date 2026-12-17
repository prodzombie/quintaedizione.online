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
    let move;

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
        move = { grip, hit, zones, stored, zone, index };
        status.classList.remove('sr-only');
        describe();
    }

    function destination() {
        const { zone, index } = move;
        if (zone.area === 'remove') return zone.label;
        const label = zone.area === 'table' ? 'Colonna ' + (zone.column + 1) : 'Cassetto';
        return label + ' · Posizione ' + (index + 1);
    }

    function describe() {
        sidebar.classList.toggle('desk-removing', move.zone.area === 'remove');
        status.textContent = move.hit.item.name + ' · ' + destination() + ' · Invio per confermare, Esc per annullare';
    }

    function finish(confirm) {
        const { grip, hit, zone, index } = move;
        sidebar.classList.remove('desk-removing');
        delete sidebar.dataset.remove;
        status.classList.add('sr-only');
        if (confirm) {
            cards.move(hit, { area: zone.area, column: zone.column, before: zone.items[index] });
            status.textContent = hit.item.name + ' · ' + (zone.area === 'remove' ? 'Rimossa' : destination());
        } else {
            grip.focus();
            status.textContent = 'Spostamento annullato';
        }
        move = null;
    }

    document.addEventListener('keydown', event => {
        if (event.isComposing) return;
        if (!move) {
            if (event.key !== ' ' || !event.target.matches('.desk-grip')) return;
            event.preventDefault();
            start(event.target);
            return;
        }
        event.stopImmediatePropagation();
        if (event.key === 'Tab') return finish(false);
        event.preventDefault();
        if (event.key === 'Escape') return finish(false);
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
