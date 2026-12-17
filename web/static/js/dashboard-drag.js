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
    let move;

    function start(grip) {
        dismiss();
        const hit = references.get(grip);
        const groups = cards.columns();
        const column = groups.findIndex(group => group.some(card => card.dataset.ref === hit.item.href));
        move = { grip, hit, groups, column: Math.max(column, 0) };
        status.classList.remove('sr-only');
        describe();
    }

    function describe() {
        status.textContent = move.hit.item.name + ' · Colonna ' + (move.column + 1) + ' · Invio per confermare, Esc per annullare';
    }

    function finish(confirm) {
        const { grip, hit, column } = move;
        move = null;
        status.classList.add('sr-only');
        if (confirm) {
            cards.pin(hit.item, hit.edition, hit.passage, { column });
            status.textContent = hit.item.name + ' · Colonna ' + (column + 1);
        } else {
            grip.focus();
            status.textContent = 'Spostamento annullato';
        }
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
        if (event.key === 'ArrowLeft' && move.column > 0) move.column--;
        if (event.key === 'ArrowRight' && move.column + 1 < move.groups.length) move.column++;
        describe();
    }, true);
}
