// Activate the deferred Google Fonts stylesheet (loaded with media="print"
// so it doesn't block first paint). Swap to media="all" once the file is in.
(function activateFonts() {
	var link = document.getElementById('font-css');
	if (!link) return;
	if (link.sheet) {
		link.media = 'all';
		return;
	}
	link.addEventListener('load', function() {
		link.media = 'all';
	}, { once: true });
})();

function bindOnce(el, key) {
	if (!el) return false;
	var attr = 'data-js-' + key;
	if (el.hasAttribute(attr)) return false;
	el.setAttribute(attr, 'true');
	return true;
}

// Copy markdown functionality with fallback support
function copyMarkdown(btn){
	const section = btn.closest('[data-md-section]') || btn.closest('article') || document;
	const contentEl = section.querySelector('[data-raw]');
	const raw = (contentEl && contentEl.getAttribute('data-raw')) || '';

	if(!raw) {
		showCopyMessage(btn, 'Nessun contenuto da copiare', 'error');
		return;
	}

	// Try modern clipboard API first
	if (navigator.clipboard && navigator.clipboard.writeText) {
		navigator.clipboard.writeText(raw).then(() => {
			showCopyMessage(btn, 'Copiato', 'success');
		}).catch(() => {
			// Fallback to legacy method if modern API fails
			copyToClipboardFallback(raw, btn);
		});
	} else {
		// Use fallback method for browsers without clipboard API
		copyToClipboardFallback(raw, btn);
	}
}

// Fallback copy method using document.execCommand
function copyToClipboardFallback(text, btn) {
	try {
		// Create temporary textarea element
		const textarea = document.createElement('textarea');
		textarea.value = text;
		textarea.style.position = 'fixed';
		textarea.style.left = '-9999px';
		textarea.style.top = '-9999px';
		textarea.style.opacity = '0';
		textarea.setAttribute('readonly', '');
		
		document.body.appendChild(textarea);
		
		// Select and copy text
		textarea.select();
		textarea.setSelectionRange(0, textarea.value.length);
		
		const successful = document.execCommand('copy');
		document.body.removeChild(textarea);
		
		if (successful) {
			showCopyMessage(btn, 'Copiato', 'success');
		} else {
			// Final fallback: select text for manual copy
			showSelectableText(text, btn);
		}
	} catch (err) {
		// Final fallback: show selectable text
		showSelectableText(text, btn);
	}
}

// Show copy message with different types
function showCopyMessage(btn, message, type = 'success') {
	// Remove any existing messages
	const existingMessage = btn.nextElementSibling;
	if (existingMessage && existingMessage.className.includes('flash-message')) {
		existingMessage.remove();
	}
	
	const flash = document.createElement('span');
	flash.className = `flash-message flash-${type}`;
	flash.textContent = message;
	btn.insertAdjacentElement('afterend', flash);
	setTimeout(() => flash.remove(), type === 'error' ? 3000 : 1200);
}

// Final fallback: show text in a modal for manual selection
function showSelectableText(text, btn) {
	const modal = document.createElement('div');
	modal.className = 'copy-text-modal';
	const content = document.createElement('div');
	content.className = 'copy-text-modal-content';
	const header = document.createElement('div');
	header.className = 'copy-text-header';
	const title = document.createElement('h3');
	title.textContent = 'Seleziona e copia il testo';
	const closeBtn = document.createElement('button');
	closeBtn.type = 'button';
	closeBtn.className = 'copy-text-close';
	closeBtn.textContent = '×';
	header.appendChild(title);
	header.appendChild(closeBtn);
	const textarea = document.createElement('textarea');
	textarea.readOnly = true;
	textarea.className = 'copy-text-area';
	textarea.value = text;
	const footer = document.createElement('div');
	footer.className = 'copy-text-footer';
	const hint = document.createElement('small');
	hint.textContent = 'Seleziona tutto il testo (Ctrl+A) e copialo (Ctrl+C)';
	footer.appendChild(hint);
	content.appendChild(header);
	content.appendChild(textarea);
	content.appendChild(footer);
	modal.appendChild(content);
	
	document.body.appendChild(modal);
	
	// Close button handler
	closeBtn.addEventListener('click', () => modal.remove());
	
	// Auto-select text and focus textarea
	setTimeout(() => {
		textarea.focus();
		textarea.select();
	}, 100);
	
	// Close modal on background click
	modal.addEventListener('click', function(e) {
		if (e.target === modal) {
			modal.remove();
		}
	});
	
	// Close modal on Escape key
	document.addEventListener('keydown', function escapeHandler(e) {
		if (e.key === 'Escape') {
			modal.remove();
			document.removeEventListener('keydown', escapeHandler);
		}
	});
}


// Breadcrumb search functionality
function initBreadcrumbSearch() {
	const searchInput = document.getElementById('bc-search');
	const searchResults = document.getElementById('bc-results');
	
	if (!searchInput || !searchResults) return;
	if (!bindOnce(searchInput, 'breadcrumb-search')) return;
	
	// Show results when typing
	searchInput.addEventListener('input', function() {
		if (this.value.trim().length > 0) {
			searchResults.classList.remove('hidden');
			searchResults.setAttribute('aria-expanded', 'true');
		} else {
			searchResults.classList.add('hidden');
			searchResults.setAttribute('aria-expanded', 'false');
		}
	});
	
	// Hide results when clicking outside
	if (!initBreadcrumbSearch._docClick) {
		initBreadcrumbSearch._docClick = true;
		document.addEventListener('click', function(e) {
			var si = document.getElementById('bc-search');
			var sr = document.getElementById('bc-results');
			if (!si || !sr) return;
			var searchContainer = si.closest('.search-container');
			if (searchContainer && !searchContainer.contains(e.target)) {
				sr.classList.add('hidden');
				sr.setAttribute('aria-expanded', 'false');
			}
		});
	}

	// Handle keyboard navigation in search input
	searchInput.addEventListener('keydown', function(e) {
		const results = searchResults.querySelectorAll('.search-result');

		if (e.key === 'Escape') {
			searchResults.classList.add('hidden');
			searchResults.setAttribute('aria-expanded', 'false');
			this.blur();
		} else if (e.key === 'ArrowDown' && results.length > 0) {
			e.preventDefault();
			results[0].focus();
		} else if (e.key === 'Enter') {
			e.preventDefault();
			// If there are search results, click the first one
			if (results.length > 0) {
				const firstResult = results[0];
				if (firstResult.href) {
					window.location.href = firstResult.href;
				} else {
					firstResult.click();
				}
			}
			// Hide search results after selection
			searchResults.classList.add('hidden');
			searchResults.setAttribute('aria-expanded', 'false');
		}
	});

	// Handle navigation within search results using event delegation
	if (!initBreadcrumbSearch._docKeydown) {
		initBreadcrumbSearch._docKeydown = true;
		document.addEventListener('keydown', function(e) {
			// Only handle if we're focused on a search result
			if (!document.activeElement.classList.contains('search-result')) return;

			var sr = document.getElementById('bc-results');
			var si = document.getElementById('bc-search');
			if (!sr) return;
			const results = Array.from(sr.querySelectorAll('.search-result[href]'));
			let currentIndex = -1;

			// Find current focused element index
			for (let i = 0; i < results.length; i++) {
				if (results[i] === document.activeElement) {
					currentIndex = i;
					break;
				}
			}

			if (e.key === 'ArrowDown') {
				e.preventDefault();
				const nextIndex = currentIndex < results.length - 1 ? currentIndex + 1 : 0;
				results[nextIndex].focus();
			} else if (e.key === 'ArrowUp') {
				e.preventDefault();
				if (currentIndex > 0) {
					results[currentIndex - 1].focus();
				} else if (si) {
					si.focus();
				}
			} else if (e.key === 'Enter') {
				e.preventDefault();
				const focusedResult = document.activeElement;
				if (focusedResult.href) {
					window.location.href = focusedResult.href;
				} else {
					focusedResult.click();
				}
				sr.classList.add('hidden');
				sr.setAttribute('aria-expanded', 'false');
			} else if (e.key === 'Escape') {
				sr.classList.add('hidden');
				sr.setAttribute('aria-expanded', 'false');
				if (si) si.focus();
			}
		});
	}
}

// Initialize breadcrumb search on page load and after HTMX swaps
document.addEventListener('DOMContentLoaded', initBreadcrumbSearch);
document.body.addEventListener('htmx:afterSwap', initBreadcrumbSearch);

// Sticky search bar scroll shadow effect
function initStickySearchShadow() {
	// Remove previous scroll handler if any (prevents leak on re-init)
	if (initStickySearchShadow._handler) {
		window.removeEventListener('scroll', initStickySearchShadow._handler);
		initStickySearchShadow._handler = null;
	}

	const searchBar = document.querySelector('.search-sticky');
	if (!searchBar) return;

	let ticking = false;
	const handleScroll = () => {
		if (!ticking) {
			window.requestAnimationFrame(() => {
				const scrolled = window.scrollY > 10;
				searchBar.classList.toggle('scrolled', scrolled);
				ticking = false;
			});
			ticking = true;
		}
	};

	initStickySearchShadow._handler = handleScroll;
	window.addEventListener('scroll', handleScroll, { passive: true });
}

document.addEventListener('DOMContentLoaded', initStickySearchShadow);
document.body.addEventListener('htmx:afterSwap', initStickySearchShadow);

// Move collection search into thumb reach after its original position scrolls away.
function initFloatingCollectionSearch() {
	if (initFloatingCollectionSearch._observer) {
		initFloatingCollectionSearch._observer.disconnect();
		initFloatingCollectionSearch._observer = null;
	}
	if (initFloatingCollectionSearch._mediaQuery && initFloatingCollectionSearch._mediaHandler) {
		initFloatingCollectionSearch._mediaQuery.removeEventListener('change', initFloatingCollectionSearch._mediaHandler);
	}

	const searchBar = document.querySelector('.search-sticky');
	const sentinel = document.querySelector('.collection-search-sentinel');
	const pageRoot = document.getElementById('page-root');
	if (!searchBar || !sentinel || !pageRoot || !('IntersectionObserver' in window)) return;

	const mediaQuery = window.matchMedia('(max-width: 640px)');
	const updateFloatingState = () => {
		const shouldFloat = mediaQuery.matches && sentinel.getBoundingClientRect().top < 0;
		if (shouldFloat) {
			pageRoot.style.setProperty('--collection-search-height', searchBar.offsetHeight + 'px');
		}
		searchBar.classList.toggle('is-floating', shouldFloat);
	};

	const observer = new IntersectionObserver(updateFloatingState, { threshold: 0 });
	observer.observe(sentinel);
	mediaQuery.addEventListener('change', updateFloatingState);

	initFloatingCollectionSearch._observer = observer;
	initFloatingCollectionSearch._mediaQuery = mediaQuery;
	initFloatingCollectionSearch._mediaHandler = updateFloatingState;
}

document.addEventListener('DOMContentLoaded', initFloatingCollectionSearch);
document.body.addEventListener('htmx:afterSwap', initFloatingCollectionSearch);

function renderCatalogSearchResults(container, results, edition) {
	container.innerHTML = '';
	if (results.length === 0) {
		var empty = document.createElement('div');
		empty.className = 'search-dropdown-empty';
		empty.textContent = 'Nessun risultato.';
		container.appendChild(empty);
		return;
	}
	results.forEach(function(result) {
		var link = document.createElement('a');
		link.className = 'search-dropdown-item';
		link.setAttribute('role', 'option');
		link.href = '/catalog/' + encodeURIComponent(result.resource_type) + '/' + encodeURIComponent(edition) + '/' + encodeURIComponent(result.slug);
		if (result.class_slug) link.search = '?class_slug=' + encodeURIComponent(result.class_slug);
		var title = document.createElement('div');
		title.className = 'search-dropdown-item-title';
		title.textContent = result.name;
		link.appendChild(title);
		var meta = document.createElement('div');
		meta.className = 'search-dropdown-item-meta';
		var type = document.createElement('span');
		type.className = 'search-dropdown-badge';
		type.textContent = result.resource_type;
		meta.appendChild(type);
		link.appendChild(meta);
		if (result.excerpt_match) {
			var snippet = document.createElement('div');
			snippet.className = 'search-dropdown-snippet';
			snippet.appendChild(document.createTextNode(result.excerpt_before || ''));
			var match = document.createElement('mark');
			match.textContent = result.excerpt_match;
			snippet.appendChild(match);
			snippet.appendChild(document.createTextNode(result.excerpt_after || ''));
			link.appendChild(snippet);
		}
		container.appendChild(link);
	});
}

function saveCatalogSearchState(input, results, edition, query, captureScroll) {
	var url = new URL(window.location.href);
	if (Array.from(query).length >= 3) url.searchParams.set('q', query);
	else url.searchParams.delete('q');
	url.searchParams.set('edition', edition);
	var state = Object.assign({}, history.state || {});
	var previous = state.catalogSearch;
	var sameSearch = previous && previous.query === query && previous.edition === edition;
	state.catalogSearch = {
		query: query,
		edition: edition,
		windowScrollY: captureScroll ? window.scrollY : (sameSearch ? previous.windowScrollY : window.scrollY),
		resultsScrollTop: captureScroll ? results.scrollTop : (sameSearch ? previous.resultsScrollTop : 0)
	};
	history.replaceState(state, '', url.pathname + url.search + url.hash);
}

function bindCatalogInput(input, results, edition) {
	if (!input || !results || !bindOnce(input, 'catalog-search')) return;
	input._catalogSearchState = { sequence: 0, timer: null, controller: null };
	var state = input._catalogSearchState;
	if (edition && bindOnce(edition, 'catalog-search-edition')) {
		edition.addEventListener('change', function() {
			input.dispatchEvent(new Event('input', { bubbles: true }));
		});
	}
	if (results && bindOnce(results, 'catalog-search-history')) {
		results.addEventListener('click', function(event) {
			if (event.target.closest('a.search-dropdown-item')) {
				saveCatalogSearchState(input, results, edition ? edition.value : '5.5e', input.value.trim(), true);
			}
		});
	}
	var params = new URLSearchParams(window.location.search);
	var restoredQuery = params.get('q') || '';
	if (restoredQuery && !input.value) {
		input.value = restoredQuery;
		if (edition && params.has('edition')) edition.value = params.get('edition');
	}
	input.addEventListener('input', function() {
		var query = input.value.trim();
		var selectedEdition = edition ? edition.value : '5.5e';
		saveCatalogSearchState(input, results, selectedEdition, query);
		state.sequence++;
		var sequence = state.sequence;
		window.clearTimeout(state.timer);
		if (state.controller) state.controller.abort();
		state.controller = null;
		results.innerHTML = '';
		if (Array.from(query).length < 3) {
			return;
		}
		state.timer = window.setTimeout(function() {
			state.controller = new AbortController();
			fetch('/catalog-search?q=' + encodeURIComponent(query) + '&edition=' + encodeURIComponent(selectedEdition), { signal: state.controller.signal })
				.then(function(response) {
					if (!response.ok) throw new Error('catalog unavailable');
					return response.json();
				})
				.then(function(data) {
					if (sequence !== state.sequence || input.value.trim() !== query) return;
					renderCatalogSearchResults(results, data, selectedEdition);
					var saved = history.state && history.state.catalogSearch;
					if (saved && saved.query === query && saved.edition === selectedEdition) {
						results.scrollTop = saved.resultsScrollTop || 0;
						window.scrollTo(0, saved.windowScrollY || 0);
					}
				})
				.catch(function() {
					if (sequence !== state.sequence || input.value.trim() !== query) return;
					var error = document.createElement('div');
					error.className = 'search-dropdown-empty';
					error.textContent = 'Ricerca temporaneamente non disponibile.';
					results.appendChild(error);
				});
		}, 120);
	});
	if (restoredQuery) input.dispatchEvent(new Event('input', { bubbles: true }));
}

// Global search (desktop inline dropdown with browse-on-focus)
function initGlobalSearch() {
	var landingInput = document.getElementById('landing-search-query');
	var landingResults = document.getElementById('landing-search-results');
	var landingEdition = document.getElementById('landing-search-edition');
	var landingForm = document.getElementById('catalog-search-form');
	bindCatalogInput(landingInput, landingResults, landingEdition);
	if (landingForm && landingResults && bindOnce(landingForm, 'catalog-search-submit')) {
		landingForm.addEventListener('submit', function(e) {
			e.preventDefault();
			var firstResult = landingResults.querySelector('a.search-dropdown-item');
			if (firstResult) window.location.href = firstResult.href;
		});
	}

	var searchInput = document.getElementById('global-search');
	var searchResults = document.getElementById('search-results');
	var searchForm = document.getElementById('search-form');
	var searchCloseBtn = document.getElementById('search-close-btn');

	if (!searchInput) return;
	var editionSelect = document.getElementById('desktop-search-edition');
	bindCatalogInput(searchInput, searchResults, editionSelect);

	// Dropdown stays hidden until the user has typed at least 2 chars; an
	// empty input clears any previous results so refocusing doesn't reopen
	// the panel.
	if (searchForm && bindOnce(searchForm, 'global-search-form')) {
		searchForm.addEventListener('htmx:beforeRequest', function(evt) {
			if (searchInput.value.trim().length < 2) {
				evt.detail.cancel = true;
				if (searchResults) {
					searchResults.innerHTML = '';
				}
			}
		});
	}

	// Enter key navigates to full search page
	if (bindOnce(searchInput, 'global-search-input')) {
		searchInput.addEventListener('keydown', function(e) {
			if (e.key === 'Enter') {
				e.preventDefault();
				var q = searchInput.value.trim();
				if (q.length >= 2) {
					window.location.href = '/srd/search?q=' + encodeURIComponent(q);
				}
			}
			// ESC key closes dropdown and clears search
			if (e.key === 'Escape') {
				e.preventDefault();
				if (searchResults) {
					searchResults.innerHTML = '';
				}
				if (searchForm) {
					searchForm.reset();
				}
				this.blur();
			}
		});
	}

	// Click outside closes dropdown (register once)
	if (!initGlobalSearch._docClick) {
		initGlobalSearch._docClick = true;
		document.addEventListener('click', function(e) {
			var si = document.getElementById('global-search');
			var sr = document.getElementById('search-results');
			if (si && sr) {
				var wrapper = si.closest('.search-container-wrapper');
				if (wrapper && !wrapper.contains(e.target)) {
					sr.innerHTML = '';
				}
			}
		});
	}

	// Sync sidebar tab clicks with hidden collection input (event delegation)
	if (searchResults && bindOnce(searchResults, 'global-search-results')) {
		searchResults.addEventListener('click', function(e) {
			var tab = e.target.closest('.search-browse-tab');
			if (tab) {
				var col = tab.getAttribute('data-collection') || '';
				var hidden = document.getElementById('desktop-collection');
				if (hidden) hidden.value = col;
			}
		});
	}

	// Close button clears and closes
	if (searchCloseBtn && bindOnce(searchCloseBtn, 'global-search-close')) {
		searchCloseBtn.addEventListener('click', function() {
			if (searchResults) {
				searchResults.innerHTML = '';
			}
			var hidden = document.getElementById('desktop-collection');
			if (hidden) hidden.value = '';
			searchInput.focus();
		});
	}
}

// Mobile search overlay (full-screen)
function initSearchOverlay() {
	var overlay = document.getElementById('search-overlay');
	var heroInput = document.getElementById('global-search');
	if (!overlay || !heroInput) return;

	var overlayInput = document.getElementById('overlay-search-input');
	var overlayResults = document.getElementById('overlay-results');
	var overlayEdition = document.getElementById('overlay-search-edition');
	var closeBtn = overlay.querySelector('.search-overlay-close');
	var isMobile = window.matchMedia('(max-width: 640px)');

	function openOverlay() {
		if (!isMobile.matches) return;
		overlay.classList.add('open');
		document.body.style.overflow = 'hidden';
		// Sync text from hero input
		if (heroInput.value) {
			overlayInput.value = heroInput.value;
		}
		var desktopEdition = document.getElementById('desktop-search-edition');
		if (desktopEdition && overlayEdition) overlayEdition.value = desktopEdition.value;
		setTimeout(function() {
			overlayInput.focus();
			// Trigger search only if text was synced; otherwise leave the
			// panel empty until the user types.
			if (Array.from(overlayInput.value.trim()).length >= 3) {
				overlayInput.dispatchEvent(new Event('input', { bubbles: true }));
			} else {
				overlayResults.innerHTML = '';
			}
		}, 50);
	}

	function closeOverlay() {
		overlay.classList.remove('open');
		document.body.style.overflow = '';
		overlayResults.innerHTML = '';
		overlayInput.value = '';
	}

	// Open overlay when hero input is focused on mobile
	if (bindOnce(heroInput, 'search-overlay-open')) {
		heroInput.addEventListener('focus', function() {
			if (isMobile.matches) {
				heroInput.blur();
				openOverlay();
			}
		});
	}

	// Close button
	if (closeBtn && bindOnce(closeBtn, 'search-overlay-close')) {
		closeBtn.addEventListener('click', closeOverlay);
	}

	// ESC closes overlay (register once)
	if (!initSearchOverlay._docKeydown) {
		initSearchOverlay._docKeydown = true;
		document.addEventListener('keydown', function(e) {
			var ol = document.getElementById('search-overlay');
			if (e.key === 'Escape' && ol && ol.classList.contains('open')) {
				ol.classList.remove('open');
				document.body.style.overflow = '';
				var olResults = document.getElementById('overlay-results');
				var olInput = document.getElementById('overlay-search-input');
				if (olResults) olResults.innerHTML = '';
				if (olInput) olInput.value = '';
			}
		});
	}

	bindCatalogInput(overlayInput, overlayResults, overlayEdition);
}

document.addEventListener('DOMContentLoaded', function() {
	initGlobalSearch();
	initSearchOverlay();
});
document.body.addEventListener('htmx:afterSwap', function() {
	initGlobalSearch();
	initSearchOverlay();
});

// Back button handler
function initBackButton() {
	const backBtn = document.getElementById('back-btn');
	if (backBtn && bindOnce(backBtn, 'back-button')) {
		backBtn.addEventListener('click', () => history.back());
	}
}

// Copy markdown button handler
function initCopyMarkdownButton() {
	if (initCopyMarkdownButton._bound) return;
	initCopyMarkdownButton._bound = true;
	document.body.addEventListener('click', function(e) {
		var catalogCopyBtn = e.target.closest('[data-copy-catalog]');
		if (catalogCopyBtn) {
			e.preventDefault();
			var format = catalogCopyBtn.getAttribute('data-copy-catalog');
			var payload = document.getElementById(format === 'markdown' ? 'catalog-markdown' : 'catalog-json');
			var raw = payload && payload.textContent;
			if (!raw) {
				showCopyMessage(catalogCopyBtn, 'Nessun contenuto da copiare', 'error');
				return;
			}
			if (navigator.clipboard && navigator.clipboard.writeText) {
				navigator.clipboard.writeText(raw).then(() => {
					showCopyMessage(catalogCopyBtn, 'Copiato', 'success');
				}).catch(() => copyToClipboardFallback(raw, catalogCopyBtn));
			} else {
				copyToClipboardFallback(raw, catalogCopyBtn);
			}
			return;
		}
		var copyBtn = e.target.closest('#copy-markdown-btn, .roll-result-copy-btn');
		if (copyBtn) {
			e.preventDefault();
			copyMarkdown(copyBtn);
			return;
		}
		var dismissBtn = e.target.closest('.error-message-dismiss');
		if (dismissBtn) {
			e.preventDefault();
			var message = dismissBtn.closest('.error-message');
			if (message) message.remove();
		}
	});
}

// Prevent form submission for search form
function initSearchFormHandler() {
	const searchForm = document.getElementById('search-form');
	if (searchForm && !searchForm.hasAttribute('action') && bindOnce(searchForm, 'search-submit')) {
		searchForm.addEventListener('submit', (e) => {
			e.preventDefault();
			return false;
		});
	}
}

// Glossary tooltip functionality
function initGlossaryTooltips() {
	if (initGlossaryTooltips._bound) return;
	initGlossaryTooltips._bound = true;

	let activeTooltip = null;
	let activeTerm = null;
	let hideTimeout = null;
	let tooltipSequence = 0;

	function removeTooltip() {
		if (activeTerm && activeTooltip && activeTerm.getAttribute('aria-describedby') === activeTooltip.id) {
			activeTerm.removeAttribute('aria-describedby');
		}
		if (activeTooltip) {
			activeTooltip.remove();
			activeTooltip = null;
		}
		activeTerm = null;
	}

	function showTooltip(term) {
		if (activeTerm === term && activeTooltip) {
			clearTimeout(hideTimeout);
			return;
		}
		removeTooltip();
		clearTimeout(hideTimeout);

		const def = term.getAttribute('data-term-def');
		const cat = term.getAttribute('data-term-cat');
		const link = term.getAttribute('data-term-link');

		const tooltip = document.createElement('div');
		tooltip.className = 'glossary-tooltip';
		tooltip.id = 'glossary-tooltip-' + (++tooltipSequence);
		tooltip.setAttribute('role', 'tooltip');
		if (cat) {
			const category = document.createElement('div');
			category.className = 'glossary-tooltip-cat';
			category.textContent = cat;
			tooltip.appendChild(category);
		}
		if (def) {
			const definition = document.createElement('div');
			definition.className = 'glossary-tooltip-def';
			definition.textContent = def;
			tooltip.appendChild(definition);
		}
		if (link) {
			const destination = document.createElement('a');
			destination.href = link;
			destination.className = 'glossary-tooltip-link';
			destination.textContent = 'Vai alla pagina →';
			tooltip.appendChild(destination);
		}

		document.body.appendChild(tooltip);
		activeTooltip = tooltip;
		activeTerm = term;
		term.setAttribute('aria-describedby', tooltip.id);

		// Position tooltip
		const rect = term.getBoundingClientRect();
		const tooltipRect = tooltip.getBoundingClientRect();

		let top = rect.bottom + window.scrollY + 8;
		let left = rect.left + window.scrollX;

		// Adjust if overflowing right edge
		if (left + tooltipRect.width > window.innerWidth - 16) {
			left = window.innerWidth - tooltipRect.width - 16;
		}
		// Adjust if overflowing left edge
		if (left < 16) {
			left = 16;
		}
		// Show above if overflowing bottom
		if (rect.bottom + tooltipRect.height + 8 > window.innerHeight) {
			top = rect.top + window.scrollY - tooltipRect.height - 8;
		}

		tooltip.style.top = top + 'px';
		tooltip.style.left = left + 'px';

		// Allow moving cursor to tooltip
		tooltip.addEventListener('mouseenter', function() {
			clearTimeout(hideTimeout);
		});
		tooltip.addEventListener('mouseleave', function() {
			hideTimeout = setTimeout(removeTooltip, 150);
		});
	}

	// Event delegation on document body
	document.body.addEventListener('mouseenter', function(e) {
		const term = e.target.closest && e.target.closest('.glossary-term');
		if (term) showTooltip(term);
	}, true);

	document.body.addEventListener('mouseleave', function(e) {
		const term = e.target.closest && e.target.closest('.glossary-term');
		if (term && (!e.relatedTarget || !term.contains(e.relatedTarget))) {
			hideTimeout = setTimeout(removeTooltip, 150);
		}
	}, true);

	document.body.addEventListener('focusin', function(e) {
		const term = e.target.closest && e.target.closest('.glossary-term');
		if (term) showTooltip(term);
	});

	document.body.addEventListener('focusout', function(e) {
		const term = e.target.closest && e.target.closest('.glossary-term');
		if (term && (!e.relatedTarget || !term.contains(e.relatedTarget))) {
			hideTimeout = setTimeout(removeTooltip, 150);
		}
	});

	// Non-link terms use tap to toggle; anchors retain native navigation.
	document.body.addEventListener('click', function(e) {
		const term = e.target.closest && e.target.closest('.glossary-term');
		if (term && term.tagName !== 'A') {
			e.preventDefault();
			if (activeTerm === term && activeTooltip) {
				removeTooltip();
			} else {
				showTooltip(term);
			}
		} else if (activeTooltip && !activeTooltip.contains(e.target)) {
			removeTooltip();
		}
	});

	// Escape key dismisses tooltip
	document.addEventListener('keydown', function(e) {
		if (e.key === 'Escape' && activeTooltip) {
			removeTooltip();
		}
	});
}

// Mobile filter overlay (full-screen, D&D Beyond style)
function initFilterOverlay() {
	var overlay = document.getElementById('filter-overlay');
	var toggleBtn = document.getElementById('filter-toggle-btn');
	if (!overlay || !toggleBtn) return;
	if (!bindOnce(overlay, 'filter-overlay')) return;

	var filtersChanged = false;

	function openOverlay() {
		filtersChanged = false;
		overlay.classList.add('open');
		overlay.classList.remove('detail');
		overlay.querySelectorAll('.filter-overlay-detail').forEach(function(d) {
			d.classList.remove('active');
		});
		document.body.style.overflow = 'hidden';
	}

	function closeOverlay() {
		overlay.classList.remove('open', 'detail');
		overlay.querySelectorAll('.filter-overlay-detail').forEach(function(d) {
			d.classList.remove('active');
		});
		document.body.style.overflow = '';
		if (filtersChanged) {
			var firstInput = document.querySelector('#search-form .filter-multiselect input[type="hidden"]');
			if (firstInput) {
				firstInput.dispatchEvent(new Event('change', { bubbles: true }));
			}
		}
	}

	function showDetail(filterName) {
		overlay.classList.add('detail');
		overlay.querySelectorAll('.filter-overlay-detail').forEach(function(d) {
			d.classList.toggle('active', d.getAttribute('data-filter-detail') === filterName);
		});
	}

	function showCategories() {
		overlay.classList.remove('detail');
		overlay.querySelectorAll('.filter-overlay-detail').forEach(function(d) {
			d.classList.remove('active');
		});
	}

	function syncOverlayFromForm() {
		document.querySelectorAll('#search-form .filter-multiselect').forEach(function(container) {
			var filterName = container.getAttribute('data-filter-name');
			var hiddenInput = container.querySelector('input[type="hidden"]');
			if (!hiddenInput) return;
			var currentValues = hiddenInput.value ? hiddenInput.value.split(',') : [];
			// Sync overlay checkboxes
			overlay.querySelectorAll('input[type="checkbox"][data-filter-name="' + filterName + '"]').forEach(function(cb) {
				cb.checked = currentValues.indexOf(cb.value) !== -1;
			});
			// Update category count badge
			var categoryEl = overlay.querySelector('.filter-overlay-category[data-filter-name="' + filterName + '"]');
			if (categoryEl) {
				var countEl = categoryEl.querySelector('.filter-overlay-category-count');
				if (currentValues.length > 0 && currentValues[0] !== '') {
					if (!countEl) {
						countEl = document.createElement('span');
						countEl.className = 'filter-overlay-category-count';
						categoryEl.querySelector('.filter-overlay-category-name').insertAdjacentElement('afterend', countEl);
					}
					countEl.textContent = currentValues.length;
				} else if (countEl) {
					countEl.remove();
				}
			}
		});
	}

	function syncFormFromOverlay(filterName) {
		var container = document.querySelector('#search-form .filter-multiselect[data-filter-name="' + filterName + '"]');
		if (!container) return;
		var hiddenInput = container.querySelector('input[type="hidden"]');
		if (!hiddenInput) return;
		var checked = [];
		overlay.querySelectorAll('input[type="checkbox"][data-filter-name="' + filterName + '"]:checked').forEach(function(cb) {
			checked.push(cb.value);
		});
		hiddenInput.value = checked.join(',');
		// Also sync the desktop dropdown checkboxes
		var dropdown = container.querySelector('.filter-multiselect-dropdown');
		if (dropdown) {
			dropdown.querySelectorAll('input[type="checkbox"]').forEach(function(cb) {
				cb.checked = checked.indexOf(cb.value) !== -1;
			});
		}
	}

	// Open overlay on mobile, toggle filter panel on desktop
	toggleBtn.addEventListener('click', function() {
		if (window.innerWidth <= 640) {
			syncOverlayFromForm();
			openOverlay();
		} else {
			var panel = document.getElementById('filter-panel');
			if (panel) {
				panel.classList.toggle('open');
			}
		}
	});

	// Close button
	overlay.querySelectorAll('.filter-overlay-close').forEach(function(btn) {
		btn.addEventListener('click', closeOverlay);
	});

	// Clear all
	overlay.querySelectorAll('.filter-overlay-clear').forEach(function(btn) {
		btn.addEventListener('click', function() {
			overlay.querySelectorAll('input[type="checkbox"]').forEach(function(cb) {
				cb.checked = false;
			});
			// Sync all filters to form
			document.querySelectorAll('#search-form .filter-multiselect').forEach(function(container) {
				var filterName = container.getAttribute('data-filter-name');
				var hiddenInput = container.querySelector('input[type="hidden"]');
				if (hiddenInput) hiddenInput.value = '';
			});
			filtersChanged = true;
			closeOverlay();
		});
	});

	// Category click → show detail
	overlay.querySelectorAll('.filter-overlay-category').forEach(function(cat) {
		cat.addEventListener('click', function() {
			showDetail(this.getAttribute('data-filter-name'));
		});
	});

	// Back button → show categories
	overlay.querySelectorAll('.filter-overlay-back').forEach(function(btn) {
		btn.addEventListener('click', showCategories);
	});

	// Checkbox changes in overlay → sync to form
	overlay.querySelectorAll('input[type="checkbox"]').forEach(function(cb) {
		cb.addEventListener('change', function() {
			var filterName = this.getAttribute('data-filter-name');
			syncFormFromOverlay(filterName);
			filtersChanged = true;
			// Update category count badge
			var categoryEl = overlay.querySelector('.filter-overlay-category[data-filter-name="' + filterName + '"]');
			if (categoryEl) {
				var checked = overlay.querySelectorAll('input[type="checkbox"][data-filter-name="' + filterName + '"]:checked');
				var countEl = categoryEl.querySelector('.filter-overlay-category-count');
				if (checked.length > 0) {
					if (!countEl) {
						countEl = document.createElement('span');
						countEl.className = 'filter-overlay-category-count';
						categoryEl.querySelector('.filter-overlay-category-name').insertAdjacentElement('afterend', countEl);
					}
					countEl.textContent = checked.length;
				} else if (countEl) {
					countEl.remove();
				}
			}
		});
	});

	// Escape key closes overlay (register once)
	if (!initFilterOverlay._docKeydown) {
		initFilterOverlay._docKeydown = true;
		document.addEventListener('keydown', function(e) {
			var ol = document.getElementById('filter-overlay');
			if (e.key === 'Escape' && ol && ol.classList.contains('open')) {
				ol.classList.remove('open', 'detail');
				ol.querySelectorAll('.filter-overlay-detail').forEach(function(d) { d.classList.remove('active'); });
				document.body.style.overflow = '';
			}
		});
	}
}

// Multi-select filter dropdowns
function initFilterMultiselect() {
	document.querySelectorAll('.filter-multiselect').forEach(function(container) {
		if (!bindOnce(container, 'filter-multiselect')) return;

		var btn = container.querySelector('.filter-multiselect-btn');
		var dropdown = container.querySelector('.filter-multiselect-dropdown');
		var hiddenInput = container.querySelector('input[type="hidden"]');
		if (!btn || !dropdown || !hiddenInput) return;

		btn.addEventListener('click', function(e) {
			e.preventDefault();
			e.stopPropagation();
			// Close other open dropdowns
			document.querySelectorAll('.filter-multiselect.open').forEach(function(other) {
				if (other !== container) other.classList.remove('open');
			});
			container.classList.toggle('open');
		});

		dropdown.querySelectorAll('input[type="checkbox"]').forEach(function(cb) {
			cb.addEventListener('change', function() {
				var checked = [];
				dropdown.querySelectorAll('input[type="checkbox"]:checked').forEach(function(c) {
					checked.push(c.value);
				});
				hiddenInput.value = checked.join(',');
				hiddenInput.dispatchEvent(new Event('change', { bubbles: true }));
			});
		});
	});

	// Close dropdowns when clicking outside (register once)
	if (!initFilterMultiselect._docClick) {
		initFilterMultiselect._docClick = true;
		document.addEventListener('click', function(e) {
			if (!e.target.closest('.filter-multiselect')) {
				document.querySelectorAll('.filter-multiselect.open').forEach(function(el) {
					el.classList.remove('open');
				});
			}
		});
	}
}

// Quick filter chips: toggle chip → sync with dropdown filter → trigger HTMX
function initQuickFilterChips() {
	document.querySelectorAll('.quick-filter-bar[data-filter-name]').forEach(function(bar) {
		var filterName = bar.getAttribute('data-filter-name');
		bar.querySelectorAll('.quick-filter-chip[data-values]').forEach(function(chip) {
			if (!bindOnce(chip, 'quick-filter-chip')) return;

			chip.addEventListener('click', function() {
				var wasActive = chip.classList.contains('active');
				var chipValues = chip.getAttribute('data-values').split(',');

				// Find the corresponding hidden input in the search form
				var container = document.querySelector('.filter-multiselect[data-filter-name="' + filterName + '"]');
				if (!container) return;
				var hiddenInput = container.querySelector('input[type="hidden"]');
				if (!hiddenInput) return;

				var currentValues = hiddenInput.value ? hiddenInput.value.split(',').filter(function(v) { return v !== ''; }) : [];

				if (wasActive) {
					// Deactivate: remove chip values from filter
					currentValues = currentValues.filter(function(v) {
						return chipValues.indexOf(v) === -1;
					});
				} else {
					// Activate: add chip values to filter (avoid duplicates)
					chipValues.forEach(function(v) {
						if (currentValues.indexOf(v) === -1) {
							currentValues.push(v);
						}
					});
				}

				hiddenInput.value = currentValues.join(',');

				// Sync desktop dropdown checkboxes
				var dropdown = container.querySelector('.filter-multiselect-dropdown');
				if (dropdown) {
					dropdown.querySelectorAll('input[type="checkbox"]').forEach(function(cb) {
						cb.checked = currentValues.indexOf(cb.value) !== -1;
					});
				}

				// Sync overlay checkboxes
				var overlay = document.getElementById('filter-overlay');
				if (overlay) {
					overlay.querySelectorAll('input[type="checkbox"][data-filter-name="' + filterName + '"]').forEach(function(cb) {
						cb.checked = currentValues.indexOf(cb.value) !== -1;
					});
				}

				hiddenInput.dispatchEvent(new Event('change', { bubbles: true }));
			});
		});
	});
}

// Filter chips: remove individual filter value or clear all
function initFilterChips() {
	document.querySelectorAll('.filter-chip').forEach(function(chip) {
		if (!bindOnce(chip, 'filter-chip')) return;

		chip.addEventListener('click', function() {
			var filterName = this.getAttribute('data-filter-name');
			var filterValue = this.getAttribute('data-filter-value');
			var container = document.querySelector('.filter-multiselect[data-filter-name="' + filterName + '"]');
			if (!container) return;

			var hiddenInput = container.querySelector('input[type="hidden"]');
			if (!hiddenInput) return;

			// Remove this specific value from the hidden input
			var currentValues = hiddenInput.value.split(',').filter(function(v) {
				return v !== '' && v !== filterValue;
			});
			hiddenInput.value = currentValues.join(',');

			// Uncheck the corresponding checkbox in desktop dropdown
			var cb = container.querySelector('input[type="checkbox"][value="' + filterValue + '"]');
			if (cb) cb.checked = false;

			// Also uncheck in overlay
			var overlayCb = document.querySelector('#filter-overlay input[type="checkbox"][data-filter-name="' + filterName + '"][value="' + filterValue + '"]');
			if (overlayCb) overlayCb.checked = false;

			hiddenInput.dispatchEvent(new Event('change', { bubbles: true }));
		});
	});

	var clearAllBtn = document.getElementById('clear-all-filters');
	if (clearAllBtn && bindOnce(clearAllBtn, 'clear-all-filters')) {
		clearAllBtn.addEventListener('click', function() {
			var form = document.getElementById('search-form');
			if (!form) return;

			form.querySelectorAll('.filter-multiselect input[type="hidden"]').forEach(function(input) {
				input.value = '';
			});
			form.querySelectorAll('.filter-multiselect input[type="checkbox"]').forEach(function(cb) {
				cb.checked = false;
			});

			// Also clear overlay checkboxes
			var overlay = document.getElementById('filter-overlay');
			if (overlay) {
				overlay.querySelectorAll('input[type="checkbox"]').forEach(function(cb) {
					cb.checked = false;
				});
			}

			// Trigger a change to fire HTMX
			var firstInput = form.querySelector('.filter-multiselect input[type="hidden"]');
			if (firstInput) {
				firstInput.dispatchEvent(new Event('change', { bubbles: true }));
			}
		});
	}
}

// Read saved theme from cookie (primary), localStorage, or system preference
function getSavedTheme() {
	var m = document.cookie.match(/(?:^|;\s*)theme=(dark|light)/);
	if (m) return m[1];
	try { var v = localStorage.getItem('theme'); if (v) return v; } catch(e) {}
	if (window.matchMedia && window.matchMedia('(prefers-color-scheme: dark)').matches) return 'dark';
	return null;
}

// Persist theme to cookie + localStorage
function saveTheme(value) {
	document.cookie = 'theme=' + value + ';path=/;max-age=31536000;SameSite=Lax';
	try { localStorage.setItem('theme', value); } catch(e) {}
}

// Apply theme class on <html> from saved preference
function applyTheme() {
	var t = getSavedTheme();
	var d = document.documentElement;
	if (t === 'dark') { d.classList.add('dark'); } else { d.classList.remove('dark'); }
}

// Theme switcher (segmented control)
function initThemeToggle() {
	var switcher = document.getElementById('theme-switcher');
	if (!switcher) return;
	var radios = switcher.querySelectorAll('input[name="theme"]');
	// Sync radio state with current theme on load
	var isDark = document.documentElement.classList.contains('dark');
	radios.forEach(function(r) { r.checked = (r.value === (isDark ? 'dark' : 'light')); });
	// Listen for changes (remove old listeners by cloning)
	radios.forEach(function(radio) {
		var clone = radio.cloneNode(true);
		radio.parentNode.replaceChild(clone, radio);
		clone.addEventListener('change', function() {
			var d = document.documentElement;
			if (this.value === 'dark') {
				d.classList.add('dark');
			} else {
				d.classList.remove('dark');
			}
			saveTheme(this.value);
		});
	});
}

// Hamburger menu toggle
function initHamburgerMenu() {
	var btn = document.getElementById('nav-hamburger');
	var menu = document.getElementById('nav-menu');
	if (!btn || !menu) return;
	if (!bindOnce(btn, 'hamburger-menu')) return;

	btn.addEventListener('click', function() {
		var expanded = btn.getAttribute('aria-expanded') === 'true';
		btn.setAttribute('aria-expanded', String(!expanded));
		menu.classList.toggle('open');
	});

	// Close menu when a nav link is clicked
	menu.querySelectorAll('.site-nav-link').forEach(function(link) {
		link.addEventListener('click', function() {
			btn.setAttribute('aria-expanded', 'false');
			menu.classList.remove('open');
		});
	});

	// Close menu when clicking outside
	document.addEventListener('click', function(e) {
		if (!btn.contains(e.target) && !menu.contains(e.target)) {
			btn.setAttribute('aria-expanded', 'false');
			menu.classList.remove('open');
		}
	});
}

// Patreon banner dismiss
function isPatreonBannerDismissed() {
	try {
		if (localStorage.getItem('patreon-banner-dismissed')) return true;
	} catch (e) {}
	return /(?:^|;\s*)patreon_banner_dismissed=1(?:;|$)/.test(document.cookie);
}

function persistPatreonBannerDismissal() {
	try {
		localStorage.setItem('patreon-banner-dismissed', '1');
	} catch (e) {}
	document.cookie = 'patreon_banner_dismissed=1;path=/;max-age=31536000;SameSite=Lax';
}

function initPatreonBanner() {
	var banner = document.getElementById('patreon-banner');
	if (!banner) return;
	if (isPatreonBannerDismissed()) {
		banner.classList.add('patreon-banner--hidden');
		return;
	}
	if (!bindOnce(banner, 'patreon-banner')) return;
	var dismissBtn = banner.querySelector('.patreon-banner-dismiss');
	if (dismissBtn) {
		dismissBtn.addEventListener('click', function() {
			banner.classList.add('patreon-banner--hidden');
			persistPatreonBannerDismissal();
		});
	}
}

function initPageSpecificScripts() {
	if (!document.getElementById('encounter-form')) return;
	if (typeof window.initEncountersPage === 'function') {
		window.initEncountersPage();
		return;
	}
	if (document.querySelector('script[data-page-script="encounters"]')) return;

	var script = document.createElement('script');
	script.src = '/static/js/encounters.js';
	script.defer = true;
	script.dataset.pageScript = 'encounters';
	script.addEventListener('load', function() {
		if (typeof window.initEncountersPage === 'function') {
			window.initEncountersPage();
		}
	});
	document.head.appendChild(script);
}

// Keyboard navigation: arrow keys for prev/next item
function initItemKeyboardNav() {
	// Remove previous handler if any (prevents leak on re-init)
	if (initItemKeyboardNav._handler) {
		document.removeEventListener('keydown', initItemKeyboardNav._handler);
		initItemKeyboardNav._handler = null;
	}

	var prevBtn = document.querySelector('.item-nav a[aria-label="Precedente"]');
	var nextBtn = document.querySelector('.item-nav a[aria-label="Successivo"]');
	if (!prevBtn && !nextBtn) return;

	function handleItemNav(e) {
		// Skip when user is typing
		var tag = document.activeElement.tagName;
		if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT' || document.activeElement.isContentEditable) return;

		if (e.altKey || e.ctrlKey || e.metaKey || e.shiftKey) return;

		if (e.key === 'ArrowLeft' && prevBtn) {
			e.preventDefault();
			prevBtn.click();
		} else if (e.key === 'ArrowRight' && nextBtn) {
			e.preventDefault();
			nextBtn.click();
		}
	}

	initItemKeyboardNav._handler = handleItemNav;
	document.addEventListener('keydown', handleItemNav);
}

// Auto-generate anchor links on headings inside .item-content
function initHeadingAnchors() {
	var container = document.querySelector('.item-content');
	if (!container) return;

	container.querySelectorAll('h2, h3').forEach(function(heading) {
		if (heading.id) return; // already has an anchor

		// Generate id from text content
		var text = heading.textContent.trim();
		var id = text.toLowerCase()
			.replace(/[^\w\s-]/g, '')
			.replace(/\s+/g, '-')
			.replace(/-+/g, '-');
		if (!id) return;

		heading.id = id;
		heading.style.position = 'relative';

		var anchor = document.createElement('a');
		anchor.href = '#' + id;
		anchor.className = 'heading-anchor';
		anchor.setAttribute('aria-label', 'Link a questa sezione');
		anchor.textContent = '#';
		heading.appendChild(anchor);
	});
}

function selectedPlainText(selection) {
	if (selection.rangeCount === 0) return '';
	var wrapper = document.createElement('div');
	wrapper.appendChild(selection.getRangeAt(0).cloneContents());
	var output = [];
	var blockTags = /^(ADDRESS|ARTICLE|BLOCKQUOTE|DD|DIV|DT|H[1-6]|LI|P|PRE|SECTION|TR)$/;
	function walk(node) {
		if (node.nodeType === Node.TEXT_NODE) {
			output.push(node.nodeValue);
			return;
		}
		if (node.nodeType !== Node.ELEMENT_NODE) return;
		if (node.tagName === 'BR') {
			output.push('\n');
			return;
		}
		var block = blockTags.test(node.tagName);
		if (block && output.length && output[output.length - 1] !== '\n') output.push('\n');
		Array.from(node.childNodes).forEach(walk);
		if (block && output.length && output[output.length - 1] !== '\n') output.push('\n');
	}
	Array.from(wrapper.childNodes).forEach(walk);
	return output.join('').replace(/\n{3,}/g, '\n\n').replace(/\n$/, '');
}

function selectedEntry(selection) {
	if (!selection || selection.isCollapsed || !selection.toString()) return null;
	var start = selection.anchorNode && (selection.anchorNode.nodeType === Node.ELEMENT_NODE ? selection.anchorNode : selection.anchorNode.parentElement);
	var end = selection.focusNode && (selection.focusNode.nodeType === Node.ELEMENT_NODE ? selection.focusNode : selection.focusNode.parentElement);
	var startEntry = start && start.closest('.item-content');
	var endEntry = end && end.closest('.item-content');
	return startEntry && startEntry === endEntry ? startEntry : null;
}

function initEntrySelectionCopy() {
	if (initEntrySelectionCopy._bound) return;
	initEntrySelectionCopy._bound = true;
	document.addEventListener('mouseup', function() {
		if (navigator.maxTouchPoints > 0 || window.matchMedia('(pointer: coarse)').matches) return;
		var selection = window.getSelection();
		if (!selectedEntry(selection)) return;
		var text = selectedPlainText(selection);
		if (!text) return;
		if (navigator.clipboard && navigator.clipboard.writeText) {
			navigator.clipboard.writeText(text).catch(function() {
				document.execCommand('copy');
			});
		} else {
			document.execCommand('copy');
		}
	});
	document.addEventListener('copy', function(event) {
		var selection = window.getSelection();
		if (!selection || selection.isCollapsed || !selection.toString()) return;
		var active = document.activeElement;
		if (active && (/^(INPUT|TEXTAREA)$/.test(active.tagName) || active.isContentEditable)) return;
		if (selectedEntry(selection)) {
			if (event.clipboardData) {
				event.clipboardData.setData('text/plain', selectedPlainText(selection));
				event.preventDefault();
			}
			return;
		}
	});
}

document.addEventListener('DOMContentLoaded', () => {
	initThemeToggle();
	initHamburgerMenu();
	initPatreonBanner();
	initBackButton();
	initCopyMarkdownButton();
	initSearchFormHandler();
	initGlossaryTooltips();
	initFilterOverlay();
	initFilterMultiselect();
	initFilterChips();
	initQuickFilterChips();
	initItemKeyboardNav();
	initHeadingAnchors();
	initEntrySelectionCopy();
	initPageSpecificScripts();
});

// Re-apply theme after htmx history restore
document.addEventListener('htmx:historyRestore', function() {
	applyTheme();
	initThemeToggle();
	initPatreonBanner();
});

// Re-apply theme when page is restored from bfcache (browser back/forward)
window.addEventListener('pageshow', function(e) {
	if (e.persisted) {
		applyTheme();
		initThemeToggle();
	}
});

document.addEventListener('htmx:afterSwap', function(evt) {
	initPatreonBanner();
	initBackButton();
	initCopyMarkdownButton();
	initSearchFormHandler();
	initFilterOverlay();
	initFilterMultiselect();
	initFilterChips();
	initQuickFilterChips();
	initItemKeyboardNav();
	initHeadingAnchors();
	initPageSpecificScripts();

	if (evt.detail && !evt.detail.isHistoryRestoreRequest) {
		var swapTarget = evt.detail.target;
		if (swapTarget && (swapTarget.id === 'page-root' || swapTarget === document.body)) {
			var itemTitle = document.getElementById('item-title');
			if (itemTitle) itemTitle.focus({ preventScroll: false });
		}
	}

	// Scroll to top of results when rows are updated (filter/pagination change)
	// Skip on history restore (browser back button) and on search input keyup
	if (evt.detail && evt.detail.target && evt.detail.target.id === 'rows' && !evt.detail.isHistoryRestoreRequest) {
		var trigger = evt.detail.requestConfig && evt.detail.requestConfig.triggeringEvent;
		var isSearchKeyup = trigger && trigger.type === 'keyup' && trigger.target && trigger.target.id === 'q';
		if (!isSearchKeyup) {
			var rows = document.getElementById('rows');
			if (rows) {
				rows.scrollIntoView({ behavior: 'smooth', block: 'start' });
			}
		}
	}
});
