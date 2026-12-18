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

function showCopyMessage(button, message, type = 'success') {
	const previous = button.nextElementSibling;
	if (previous?.classList.contains('flash-message')) previous.remove();
	const flash = document.createElement('span');
	flash.setAttribute('role', 'status');
	flash.className = 'flash-message flash-' + type;
	flash.textContent = message;
	button.after(flash);
	setTimeout(() => flash.remove(), type === 'error' ? 3000 : 1200);
}

// A textarea outside a modal reader is inert. Keep the dialog inside the
// article so navigating away also removes any pending manual copy.
function copyToClipboardFallback(text, button) {
	if (!button.isConnected) return;
	const modal = document.createElement('dialog');
	modal.className = 'copy-text-modal';
	modal.setAttribute('aria-label', 'Copia il testo');
	modal.innerHTML = `
		<div class="copy-text-header">
			<strong>Seleziona e copia il testo</strong>
			<button type="button" class="copy-text-close" aria-label="Chiudi copia">×</button>
		</div>
		<textarea class="copy-text-area" aria-label="Testo da copiare" readonly autofocus></textarea>`;
	button.closest('article').append(modal);
	modal.addEventListener('close', () => {
		modal.remove();
		button.focus({ preventScroll: true });
	}, { once: true });
	modal.querySelector('button').addEventListener('click', () => modal.close());
	modal.addEventListener('click', event => {
		if (event.target === modal) modal.close();
	});
	const field = modal.querySelector('textarea');
	field.value = text;
	modal.showModal();
	field.select();
	try {
		if (document.execCommand('copy')) {
			modal.close();
			showCopyMessage(button, 'Copiato');
		}
	} catch {
		// Leave the text selected for manual copy.
	}
}

async function copyCatalogEntry(event) {
	const button = event.target.closest('[data-copy-catalog]');
	if (!button) return;
	event.preventDefault();
	const format = button.dataset.copyCatalog;
	const raw = button.closest('article').querySelector('#catalog-' + format)?.textContent;
	if (!raw) {
		showCopyMessage(button, 'Nessun contenuto da copiare', 'error');
		return;
	}
	try {
		await navigator.clipboard.writeText(raw);
		showCopyMessage(button, 'Copiato');
	} catch {
		copyToClipboardFallback(raw, button);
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
	document.addEventListener('click', copyCatalogEntry);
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
