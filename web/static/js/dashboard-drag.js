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
    const drawerList = drawer.querySelector('ul');
    const sidebar = desk.querySelector('.desk-sidebar');
    const row = desk.querySelector('.desk-cards');
    const empty = desk.querySelector('.desk-empty');
    const reduced = matchMedia('(prefers-reduced-motion: reduce)');
    const narrow = matchMedia('(max-width: 640px)');
    const shifting = new WeakMap();
    let move, pointer, released;

    function overlay(className) {
        const node = document.createElement('div');
        node.className = className;
        node.setAttribute('aria-hidden', 'true');
        desk.append(node);
        return node;
    }

    function lift({ item, edition }) {
        const floating = overlay('desk-float');
        const title = document.createElement('strong');
        title.textContent = item.name;
        const meta = document.createElement('small');
        meta.textContent = [item.kind, edition === '5e' ? '2014' : '2024'].filter(Boolean).join(' · ');
        floating.append(title, meta);
        if (!reduced.matches) floating.animate([{ scale: '.94', opacity: .6 }, { scale: '1', opacity: 1 }],
            { duration: 140, easing: 'ease-out' });
        return floating;
    }

    function landingTarget(href, zone) {
        if (!zone) return move.origin;
        const record = cards.record(href);
        if (zone.area === 'table') return record.card;
        if (zone.area === 'drawer') return drawer.open ? record.li : drawer.querySelector('summary');
        const match = Array.from(sidebar.querySelectorAll('.desk-location')).find(el => el.dataset.ref === href);
        const hit = match?.closest('.desk-hit');
        if (hit) {
            const box = hit.getBoundingClientRect();
            const rail = sidebar.querySelector('.desk-rail').getBoundingClientRect();
            if (box.top >= rail.top && box.bottom <= rail.bottom) return hit;
        }
        return sidebar.querySelector('.desk-search');
    }

    // Only the floating shell changes size. The real text keeps its proportions
    // and the destination is usable immediately, even during the landing.
    function settle(floating, target) {
        if (reduced.matches || !target.isConnected) return floating.remove();
        // A release can interrupt the resize halfway between two destinations.
        const from = floating.getBoundingClientRect();
        const start = { translate: from.left + 'px ' + from.top + 'px', opacity: 1,
            width: floating.offsetWidth + 'px', height: floating.offsetHeight + 'px' };
        floating.style.transition = 'none';
        const box = target.getBoundingClientRect();
        const width = target.matches('.desk-card, .desk-hit') ? box.width : Math.min(210, box.width);
        const end = { translate: box.left + 'px ' + box.top + 'px', rotate: '0deg',
            width: width + 'px', height: box.height + 'px' };
        const animation = floating.animate([
            start,
            { ...end, opacity: .85, offset: .78 },
            { ...end, opacity: 0 }
        ], { duration: 260, easing: 'cubic-bezier(.22,.75,.22,1)' });
        animation.onfinish = animation.oncancel = () => floating.remove();
        target.animate([{ opacity: .25 }, { opacity: 1 }], { duration: 220, easing: 'ease-out' });
    }

    function start(grip) {
        dismiss();
        const hit = references.get(grip) || cards.record(grip.closest('[data-ref]').dataset.ref);
        // A late preview can change automatic wrapping before the user confirms.
        const layout = cards.columns();
        const lists = row.querySelectorAll('.desk-column');
        const columns = layout.map((items, column) => ({
            area: 'table', column, list: lists[column], items: items.slice(),
        }));
        const stored = { area: 'drawer', list: drawerList, items: Array.from(drawerList.children) };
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
        const origin = grip.closest('.desk-hit, .desk-card, li');
        origin.classList.add('desk-origin');
        move = { grip, origin, hit, layout, zones, columns, stored, zone, index, slot: overlay('desk-slot'),
            scrollLeft: row.scrollLeft,
            scrollTops: [...lists, drawerList].map(list => [list, list.scrollTop]),
            initial: zone === stored ? columns[0] : zone, initialIndex: zone === stored ? 0 : index };
        desk.classList.add('desk-moving');
        if (pointer) {
            move.floating = lift(hit);
        } else {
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
        if (move.floating) {
            const area = move.zone?.area || '';
            if (move.floating.dataset.area !== area) move.floating.dataset.area = area;
        }
        sidebar.classList.toggle('desk-removing', move.zone?.area === 'remove');
        drawer.classList.toggle('desk-receiving', move.zone === move.stored);
        const description = move.hit.item.name + (move.zone ? ' · ' + destination() : '') +
            (pointer ? '' : ' · Invio per confermare, Esc per annullare');
        if (status.textContent !== description) status.textContent = description;
        showSlot();
    }

    function deckBounds() {
        const style = getComputedStyle(row);
        const box = (row.firstElementChild ? row : empty).getBoundingClientRect();
        const gap = parseFloat(style.columnGap);
        const padding = parseFloat(style.paddingLeft);
        const visible = Number(style.getPropertyValue('--columns'));
        const step = (box.width - 2 * padding + gap) / visible;
        return { left: box.left + padding - row.scrollLeft, step, gap, visible,
            top: box.top + parseFloat(style.paddingTop), bottom: box.bottom - parseFloat(style.paddingBottom) };
    }

    // Measure slots in layout coordinates. The animated card edges must
    // never move the insertion threshold under a stationary pointer.
    function layoutTop(item) {
        const parent = item.offsetParent;
        return parent.getBoundingClientRect().top + item.offsetTop - parent.scrollTop;
    }

    // Revealing the dropped card can scroll the deck or a column. Measure
    // movement within each list so stationary handles stay visible on focus.
    function listPosition(item) {
        const box = item.getBoundingClientRect();
        return {
            left: box.left + (row.contains(item) ? row.scrollLeft : 0),
            top: box.top + (item.offsetParent?.scrollTop ?? 0),
        };
    }

    function flip(items, change) {
        if (reduced.matches) return change();
        const from = items.filter(item => item.offsetParent).map(item => [item, listPosition(item)]);
        for (const [item] of from) shifting.get(item)?.cancel();
        change();
        for (const [item, first] of from) {
            const last = listPosition(item);
            const dx = first.left - last.left;
            const dy = first.top - last.top;
            if (Math.abs(dx) < 1 && Math.abs(dy) < 1) continue;
            shifting.set(item, item.animate([
                { transform: 'translate(' + dx + 'px,' + dy + 'px)' }, { transform: 'none' }
            ], { duration: 150, easing: 'ease-out' }));
        }
    }

    function makeRoom(items) {
        const previous = move.shifted || [];
        if (previous[0] === items[0]) return;
        flip([...new Set([...previous, ...items])], () => {
            for (const node of previous) node.classList.remove('desk-shifted');
            for (const node of items) node.classList.add('desk-shifted');
        });
        move.shifted = items;
    }

    function showSlot() {
        const { slot, zone, index } = move;
        slot.hidden = !zone || zone.area === 'remove' || (zone === move.stored && !drawer.open);
        const mobile = narrow.matches && zone?.area === 'table';
        makeRoom(slot.hidden || mobile ? [] : zone.items.slice(index));
        if (slot.hidden) return;
        slot.toggleAttribute('data-empty-column', zone.area === 'table' && !zone.items.length);
        if (mobile && row.firstElementChild) {
            const box = row.getBoundingClientRect();
            const before = zone.items[index];
            const after = zone.items[index - 1];
            const right = after && (!before || after.getBoundingClientRect().right > box.left);
            slot.style.width = '125px';
            slot.style.left = (right ? box.right - 137 : box.left + 12) + 'px';
            slot.style.top = box.top + 'px';
            slot.textContent = right ? 'Inserisci dopo' : 'Inserisci prima';
            return;
        }
        let deck = deckBounds();
        if (!pointer && zone.area === 'table') {
            const first = (zone.column + 1 - deck.visible) * deck.step;
            const last = zone.column * deck.step;
            if (row.scrollLeft < first || row.scrollLeft > last) {
                row.scrollLeft = Math.min(last, Math.max(first, row.scrollLeft));
                deck = deckBounds();
            }
        }
        const { left, width, top, bottom } = zone === move.stored ? drawerList.getBoundingClientRect() :
            { left: deck.left + zone.column * deck.step, width: deck.step - deck.gap, top: deck.top, bottom: deck.bottom };
        const next = zone.items[index];
        const last = zone.items[index - 1];
        let y = top;
        if (next) y = layoutTop(next);
        else if (last) y = layoutTop(last) + last.offsetHeight + (zone === move.stored ? 0 : deck.gap);
        slot.style.left = left + 'px';
        slot.style.width = width + 'px';
        const visibleY = Math.max(top, Math.min(bottom - slot.offsetHeight, y));
        if (!pointer && zone.list) zone.list.scrollTop += y - visibleY;
        slot.style.top = visibleY + 'px';
        const label = destination();
        if (slot.textContent !== label) slot.textContent = label;
    }

    function finish(confirm) {
        if (pointer) {
            const { id, frame } = pointer;
            if (move) released = { x: pointer.x, y: pointer.y };
            cancelAnimationFrame(frame);
            pointer = null;
            if (desk.hasPointerCapture(id)) desk.releasePointerCapture(id);
        }
        if (!move) return;
        const { grip, hit, zone, index } = move;
        move.slot.remove();
        move.origin.classList.remove('desk-origin');
        desk.classList.remove('desk-moving');
        drawer.classList.remove('desk-receiving');
        sidebar.classList.remove('desk-removing');
        delete sidebar.dataset.remove;
        status.classList.add('sr-only');
        // The carousel snaps directly to the moved card. Sliding the other
        // pages from their old screen coordinates would cover it.
        const neighbors = narrow.matches ? move.stored.items : move.zones.flatMap(z => z.items);
        flip(neighbors, () => {
            for (const node of move.shifted || []) node.classList.remove('desk-shifted');
            if (confirm && zone) cards.move(hit, {
                area: zone.area, column: zone.column, before: zone.items[index], layout: move.layout,
            });
        });
        if (confirm && zone) {
            status.textContent = hit.item.name + ' · ' + (zone.area === 'remove' ? 'Rimossa' : destination());
        } else {
            row.scrollLeft = move.scrollLeft;
            for (const [list, top] of move.scrollTops) list.scrollTop = top;
            grip.focus();
            status.textContent = 'Spostamento annullato';
        }
        if (move.floating) settle(move.floating, landingTarget(hit.item.href, confirm && zone));
        move = null;
    }

    // Pointer capture keeps events on the desk. Hit-test the actual point
    // independently, using the same ordered destinations as the keyboard.
    function pointAt(x, y) {
        const { floating } = move;
        const drawerTop = drawer.getBoundingClientRect().top;
        floating.style.setProperty('--pointer-x', x + 'px');
        floating.style.setProperty('--pointer-y', y + 'px');
        floating.style.setProperty('--drawer-top', drawerTop + 'px');
        floating.toggleAttribute('data-above', y >= drawerTop || pointer.touch || narrow.matches);
        const tilt = Math.max(-3, Math.min(3, (x - pointer.x) * .1));
        if (!reduced.matches) floating.style.rotate = (tilt - 1) + 'deg';
        pointer.x = x;
        pointer.y = y;
        const under = document.elementFromPoint(x, y);
        let zone;
        if (narrow.matches && under?.closest('.desk-table') && !drawer.contains(under)) {
            const box = row.getBoundingClientRect();
            const card = Array.from(row.querySelectorAll('.desk-card')).find(node =>
                x < box.left + node.offsetLeft + node.offsetWidth + 12 - row.scrollLeft);
            const group = move.columns.find(col => col.items.includes(card));
            if (group) {
                move.zone = group;
                const center = box.left + card.offsetLeft + card.offsetWidth / 2 - row.scrollLeft;
                move.index = group.items.indexOf(card) + Number(x >= center);
            } else {
                move.zone = move.initial;
                move.index = move.initialIndex;
            }
            return describe();
        }
        if (drawer.contains(under)) {
            zone = move.stored;
        } else if (sidebar.contains(under)) {
            zone = move.zones.find(z => z.area === 'remove');
        } else if (under?.closest('.desk-table')) {
            const { left, step, gap } = deckBounds();
            const column = Math.floor((x - left + gap / 2) / step);
            zone = move.columns[Math.min(move.columns.length - 1, Math.max(0, column))];
        }
        let index = 0;
        if (zone) {
            index = zone.items.length;
            if (zone !== move.stored || under.closest('.desk-drawer ul')) {
                const next = zone.items.findIndex(node => y < layoutTop(node) + node.offsetHeight / 2);
                if (next >= 0) index = next;
            }
        }
        move.zone = zone;
        move.index = index;
        describe();
    }

    function speed(point, start, end) {
        const edge = Math.min(48, (end - start) / 3);
        if (point < start || point > end) return 0;
        if (point < start + edge) return -Math.ceil((start + edge - point) / 3);
        if (point > end - edge) return Math.ceil((point - end + edge) / 3);
        return 0;
    }

    // Keep scrolling when the pointer is stationary, updating the slot after
    // each step. Only the table, a manual column or the open drawer can move.
    function scrollEdges() {
        const { zone } = move;
        const { x, y } = pointer;
        pointer.frame = 0;
        if (!zone || zone.area === 'remove') return;
        let changed = false;
        if (zone.area === 'table') {
            const box = row.getBoundingClientRect();
            const left = row.scrollLeft;
            row.scrollLeft += speed(x, box.left, box.right);
            changed = left !== row.scrollLeft;
        }
        const { list } = zone;
        if (list) {
            const box = list.getBoundingClientRect();
            const top = list.scrollTop;
            list.scrollTop += speed(y, box.top, box.bottom);
            changed ||= top !== list.scrollTop;
        }
        if (changed) {
            pointAt(x, y);
            pointer.frame = requestAnimationFrame(scrollEdges);
        }
    }

    desk.addEventListener('pointerdown', event => {
        if (move && !pointer) finish(false);
        const grip = event.target.closest('.desk-grip');
        if (pointer || !grip || !event.isPrimary || event.button !== 0) return;
        event.preventDefault();
        // A partial result can be replaced while its handle is held.
        desk.setPointerCapture(event.pointerId);
        pointer = { grip, id: event.pointerId, x: event.clientX, y: event.clientY, touch: event.pointerType === 'touch' };
    });
    desk.addEventListener('pointermove', event => {
        released = null;
        if (event.pointerId !== pointer?.id) return;
        if (!move) {
            if (Math.hypot(event.clientX - pointer.x, event.clientY - pointer.y) < 6) return;
            start(pointer.grip);
        }
        pointAt(event.clientX, event.clientY);
        if (!pointer.frame) pointer.frame = requestAnimationFrame(scrollEdges);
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
        if (event.key === 'Escape' && (move || pointer)) {
            event.stopImmediatePropagation();
            event.preventDefault();
            return finish(false);
        }
        if (!move) {
            if (pointer || event.key !== ' ' || !event.target.matches('.desk-grip')) return;
            event.preventDefault();
            start(event.target);
            return;
        }
        event.stopImmediatePropagation();
        if (event.key === 'Tab') return finish(false);
        event.preventDefault();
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

    // Releasing capture fires pointerenter on the link underneath the card.
    // A real hover at a different point must still work on the very next event.
    return event => released && event.clientX === released.x && event.clientY === released.y;
}
