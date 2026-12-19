// Only a subclass needs a query parameter to identify the catalog entry.
// Keep the original URL in browser history, including any shared link tags.
function catalogReference({ pathname, search }) {
    if (!pathname.startsWith('/catalog/subclasses/')) return pathname;
    const parent = new URLSearchParams(search).get('class_slug');
    return parent ? pathname + '?' + new URLSearchParams({ class_slug: parent }) : pathname;
}

// The 2014 rule tree supplies separate child entries. Long 2024 chapters
// instead have headings in the same article. Reuse their shareable anchors.
function catalogRuleIndex(body) {
    const rule = body.querySelector('[data-catalog-resource="rules"] > #catalog-rule');
    if (!rule) return;
    const headings = rule.querySelectorAll('.item-description h2[id]');
    if (headings.length < 3) return;
    const index = document.createElement('div');
    index.id = 'catalog-index';
    index.dataset.catalogPanel = 'Indice';
    const list = document.createElement('ol');
    for (const heading of headings) {
        const link = document.createElement('a');
        link.href = '#' + heading.id;
        link.textContent = heading.textContent.replace(/#$/, '').trim();
        heading.tabIndex = -1;
        const item = document.createElement('li');
        item.append(link);
        list.append(item);
    }
    index.append(list);
    rule.after(index);
}

// Without enhancement each panel is an ordinary part of the article.
function catalogTabs(body, target, onChange) {
    catalogRuleIndex(body);
    const panels = Array.from(body.querySelectorAll('article > [data-catalog-panel]'));
    if (panels.length < 2) return;

    const list = document.createElement('div');
    list.className = 'catalog-tabs';
    list.setAttribute('role', 'tablist');
    list.setAttribute('aria-label', 'Sezioni della voce');
    panels[0].before(list);

    function select(index, focus) {
        panels.forEach((panel, i) => {
            panel.hidden = i !== index;
            tabs[i].setAttribute('aria-selected', String(i === index));
            tabs[i].tabIndex = i === index ? 0 : -1;
        });
        if (focus) {
            body.scrollTop = 0;
            tabs[index].focus({ preventScroll: true });
            onChange(panels[index].id);
        }
        tabs[index].scrollIntoView({ block: 'nearest', inline: 'nearest', behavior: 'instant' });
    }

    const tabs = panels.map((panel, index) => {
        const tab = document.createElement('button');
        tab.type = 'button';
        tab.textContent = panel.dataset.catalogPanel;
        tab.id = panel.id + '-tab';
        tab.setAttribute('role', 'tab');
        tab.setAttribute('aria-controls', panel.id);
        panel.setAttribute('role', 'tabpanel');
        panel.setAttribute('aria-labelledby', tab.id);
        panel.tabIndex = 0;
        tab.addEventListener('click', () => select(index, true));
        tab.addEventListener('keydown', event => {
            if (event.altKey || event.metaKey || event.ctrlKey) return;
            const count = panels.length;
            const next = {
                ArrowLeft: (index + count - 1) % count,
                ArrowRight: (index + 1) % count,
                Home: 0, End: count - 1,
            }[event.key];
            if (next === undefined) return;
            event.preventDefault();
            select(next, true);
        });
        list.append(tab);
        return tab;
    });
    function reveal(node) {
        const index = panels.findIndex(panel => panel.contains(node));
        if (index >= 0) select(index, false);
    }
    reveal(target?.closest('[data-catalog-panel]') || panels[0]);
    return reveal;
}

// Each reader visit owns a history entry. The dashboard stays in the document,
// including the original results, drawer, and scroll positions.
function dashboardReader(dialog, handlers) {
    'use strict';
    const { sourceFor, afterClose, bindEntryLinks, pinTemplate, saveEntry, record } = handlers;
    const body = dialog.querySelector('.desk-reader-body');
    const back = dialog.querySelector('.desk-reader-back');
    const stash = dialog.querySelector('.desk-reader-stash');
    const close = dialog.querySelector('.desk-reader-close');
    const save = pinTemplate.cloneNode(true);
    const label = document.createElement('span');
    save.append(label);
    save.hidden = true;
    stash.before(save);

    function showActions(state) {
        const saved = record(state.ref);
        save.hidden = false;
        save.disabled = !!saved?.card;
        label.textContent = save.disabled ? 'Fissata' : 'Fissa';
        save.title = label.textContent;
        save.setAttribute('aria-label', label.textContent);
        stash.hidden = false;
        stash.disabled = !!saved?.li;
        stash.textContent = stash.disabled ? 'Nel cassetto' : 'Metti da parte';
    }

    function saveTo(area) {
        if (closing) return;
        const state = history.state.reader;
        saveEntry(state, dialog.getAttribute('aria-label'), area);
        if (state.parentTitle) return leave();
        showActions(state);
        body.focus({ preventScroll: true });
    }

    save.addEventListener('click', () => saveTo('table'));
    stash.addEventListener('click', () => saveTo('drawer'));

    const homeTitle = dialog.dataset.homeTitle;
    let request;
    let revealPanel;
    let source;
    let closing = false;
    // popstate fires after the browser has selected the destination. Keep
    // the outgoing offset by depth without retaining articles or responses.
    const offsets = [];
    let displayedDepth;

    function rememberPosition() {
        if (displayedDepth != null) offsets[displayedDepth] = body.scrollTop;
        // The source card may have moved to the drawer while reading.
        const card = displayedDepth === 1 && source?.cardRef && record(source.cardRef);
        if (card) {
            card.position = {
                top: body.scrollTop,
                panel: body.querySelector('[role="tabpanel"]:not([hidden])')?.id,
            };
        }
        displayedDepth = undefined;
    }

    function display(state) {
        const heading = body.querySelector('h1,h2');
        if (heading) {
            dialog.setAttribute('aria-label', heading.textContent);
            document.title = heading.textContent + ' — quintaedizione.online';
        }
        showActions(state);
        initHeadingAnchors();
        bindEntryLinks(body, state.ref.split('/')[3]);
        const anchor = document.getElementById(location.hash.slice(1));
        const target = anchor || body.querySelector('[data-passage]');
        const savedPanel = state.panel && document.getElementById(state.panel);
        revealPanel = catalogTabs(body, anchor || savedPanel || target, panel => {
            // A tab switch stays in this visit and supersedes its previous anchor.
            history.replaceState({ reader: { ...state, panel, top: 0 } }, '', location.pathname + location.search);
        });
        body.focus({ preventScroll: true });
        displayedDepth = state.depth;
        const top = offsets[state.depth] ?? state.top;
        body.scrollTop = top ?? 0;
        if (top == null && target && body.contains(target)) {
            target.scrollIntoView({ block: anchor ? 'start' : 'center', behavior: 'instant' });
        }
    }

    function notice(text) {
        const message = document.createElement('p');
        message.setAttribute('role', 'status');
        message.textContent = text;
        body.prepend(message);
    }

    async function read(state, initialArticle) {
        request?.abort();
        close.hidden = !!state.parentTitle;
        back.hidden = !state.parentTitle;
        if (state.parentTitle) {
            back.querySelector('span').textContent = state.parentTitle;
            back.setAttribute('aria-label', 'Torna a ' + state.parentTitle);
            back.title = 'Torna a ' + state.parentTitle + ' (Esc)';
        }
        if (!dialog.open) dialog.showModal();
        // A reload needs a fragment only for a passage absent from the public URL.
        if (initialArticle && !state.at) return display(state);

        const controller = request = new AbortController();
        body.scrollTop = 0;
        save.hidden = true;
        stash.hidden = true;
        if (!initialArticle) body.textContent = 'Caricamento…';
        body.setAttribute('aria-busy', 'true');
        dialog.setAttribute('aria-label', 'Dettaglio');
        const params = new URLSearchParams({ ref: state.ref });
        if (state.at) params.set('at', state.at);
        try {
            const fetchEntry = () => fetch('/dashboard/entry?' + params, { signal: controller.signal });
            let response = await fetchEntry();
            const expired = response.status === 410 && state.at;
            if (expired && !controller.signal.aborted) {
                // A saved excerpt can disappear while the article remains available.
                params.delete('at');
                response = await fetchEntry();
            }
            if (!response.ok) throw new Error('entry');
            const html = await response.text();
            if (controller.signal.aborted) return;
            // Only the same-origin, server-rendered entry fragment is inserted here.
            body.removeAttribute('aria-busy');
            body.innerHTML = html;
            if (expired) {
                notice('Passaggio non più disponibile. Ecco la voce completa.');
                delete state.at;
                history.replaceState({ reader: state }, '');
            }
            display(state);
        } catch {
            if (controller.signal.aborted) return;
            if (initialArticle) {
                notice('Non è stato possibile evidenziare il passaggio. Ecco la voce completa.');
                display(state);
                return;
            }
            const error = document.createElement('p');
            error.setAttribute('role', 'alert');
            error.textContent = 'Voce completa non disponibile. ';
            const retry = document.createElement('button');
            retry.type = 'button';
            retry.textContent = 'Riprova';
            retry.addEventListener('click', () => read(state));
            error.append(retry);
            body.replaceChildren(error);
        } finally {
            if (!controller.signal.aborted) body.removeAttribute('aria-busy');
        }
    }

    function hide() {
        request?.abort();
        revealPanel = undefined;
        displayedDepth = undefined;
        dialog.close();
        body.replaceChildren();
        document.title = homeTitle;
        afterClose(source?.trigger);
        source = null;
    }

    function leave() {
        if (closing) return;
        const state = history.state.reader;
        if (state.depth) {
            closing = true;
            history.back();
        } else {
            // A direct link has no dashboard behind it in browser history.
            history.replaceState(null, '', state.home);
            hide();
        }
    }

    back.addEventListener('click', leave);
    dialog.addEventListener('cancel', event => {
        event.preventDefault();
        leave();
    });
    dialog.addEventListener('click', event => {
        if (event.target === dialog || close.contains(event.target)) {
            event.preventDefault();
            leave();
        }
    });
    window.addEventListener('popstate', event => {
        closing = false;
        rememberPosition();
        const state = event.state?.reader;
        // Closing a bookmark replaces it with the dashboard. Forward now
        // opens its first linked detail with the dashboard behind it.
        if (!dialog.open && state?.depth === 1 && state.parentTitle) {
            delete state.parentTitle;
            history.replaceState({ reader: state }, '');
        }
        if (state) read(state);
        else if (dialog.open) hide();
    });

    document.addEventListener('click', event => {
        if (event.defaultPrevented || event.button || event.ctrlKey || event.metaKey ||
            event.altKey || event.shiftKey) return;
        const link = event.target.closest('a[href]');
        if (!link || link.origin !== location.origin || link.target || link.hasAttribute('download')) return;
        if (body.contains(link) && link.getAttribute('href').startsWith('#')) {
            event.preventDefault();
            const target = document.getElementById(link.hash.slice(1));
            if (!target || !body.contains(target)) return;
            revealPanel?.(target);
            if (!target.hasAttribute('tabindex')) target.tabIndex = -1;
            const panel = target.closest('[data-catalog-panel]')?.id;
            history.replaceState({ reader: { ...history.state.reader, panel, top: undefined } }, '', link.hash);
            target.focus({ preventScroll: true });
            target.scrollIntoView({ block: 'start', behavior: 'instant' });
            return;
        }
        if (!/^\/catalog\/[\w-]+\/(5e|5\.5e)\/[^/]+$/.test(link.pathname)) return;
        event.preventDefault();
        rememberPosition();
        const previous = history.state?.reader;
        if (previous) history.replaceState({ reader: { ...previous, top: body.scrollTop } }, '');
        const hit = sourceFor(link);
        if (!previous) source = hit;
        const state = {
            // Only a pinned card opens at a passage. Keep the search match for pinning.
            ref: catalogReference(link), at: link.dataset.at, resultAt: hit.resultAt,
            ...record(hit.cardRef)?.position,
            parentTitle: previous && dialog.getAttribute('aria-label'),
            depth: (previous?.depth || 0) + 1,
            home: previous?.home || location.pathname + location.search,
        };
        offsets.length = state.depth;
        history.pushState({ reader: state }, '', link.href);
        read(state);
    });

    const article = body.querySelector('article');
    if (article) {
        // The server exposes direct links even without JavaScript.
        const state = history.state?.reader || {
            ref: catalogReference(location), depth: 0,
            home: '/?edition=' + article.dataset.catalogEdition,
        };
        history.replaceState({ reader: state }, '');
        dialog.removeAttribute('open');
        read(state, article);
    }
}
