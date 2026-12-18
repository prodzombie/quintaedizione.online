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


// Handle exports in the reader and in generator results.
function initCatalogCopy() {
	if (initCatalogCopy._bound) return;
	initCatalogCopy._bound = true;
	document.body.addEventListener('click', function(e) {
		var catalogCopyBtn = e.target.closest('[data-copy-catalog]');
		if (catalogCopyBtn) {
			e.preventDefault();
			var format = catalogCopyBtn.getAttribute('data-copy-catalog');
			var payload = catalogCopyBtn.closest('article').querySelector(format === 'markdown' ? '#catalog-markdown' : '#catalog-json');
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
	});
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

		var baseId = id;
		var suffix = 2;
		while (document.getElementById(id)) {
			id = baseId + '-' + suffix++;
		}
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
	initCatalogCopy();
	initEntrySelectionCopy();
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
