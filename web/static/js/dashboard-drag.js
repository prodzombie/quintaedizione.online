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
        const hit = references.get(grip) || cards.record(grip.closest('[data-ref]').dataset.ref);
        const groups = cards.columns();
        const card = cards.record(hit.item.href)?.card;
        const column = Math.max(0, groups.findIndex(group => group.includes(card)));
        const group = groups[column];
        const index = card ? group.indexOf(card) : group.length;
        if (card) group.splice(index, 1);
        move = { grip, hit, groups, column, index };
        status.classList.remove('sr-only');
        describe();
    }

    function describe() {
        status.textContent = move.hit.item.name + ' · Colonna ' + (move.column + 1) +
            ' · Posizione ' + (move.index + 1) + ' · Invio per confermare, Esc per annullare';
    }

    function finish(confirm) {
        const { grip, hit, groups, column, index } = move;
        move = null;
        status.classList.add('sr-only');
        if (confirm) {
            cards.pin(hit.item, hit.edition, hit.passage, { column, before: groups[column][index] });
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
        if (event.key === 'ArrowUp') move.index--;
        if (event.key === 'ArrowDown') move.index++;
        move.index = Math.min(move.groups[move.column].length, Math.max(0, move.index));
        describe();
    }, true);
}
