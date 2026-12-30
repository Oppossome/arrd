// Shared behaviour for the mockup: drawing, page shell, cards and actions.
// Classic scripts (not modules) so the pages open straight from disk.
//
// Buttons carry data-act (a name in ACTIONS) and data-arg. Pages register
// their draw function with startPage(); it runs again after every change.

const ICONS = {
	film: 'M4 4h16v16H4zM4 9h16M4 15h16M9 4v16M15 4v16',
	tv: 'M3 6h18v12H3zM8 21h8M12 18v3',
	folder: 'M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z',
	download: 'M12 3v12M7 10l5 5 5-5M5 21h14',
	settings: 'M4 7h9M17 7h3M4 17h3M11 17h9M15 5v4M9 15v4',
	search: 'M11 19a8 8 0 1 0 0-16 8 8 0 0 0 0 16zM21 21l-4.3-4.3',
	plus: 'M12 5v14M5 12h14',
	x: 'M18 6 6 18M6 6l12 12',
	trash: 'M3 6h18M8 6V4h8v2M6 6l1 14h10l1-14',
	pause: 'M8 5v14M16 5v14',
	play: 'M7 4v16l13-8z',
	shield: 'M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z',
	star: 'm12 2 3.1 6.3 6.9 1-5 4.9 1.2 6.8L12 17.8 5.8 21l1.2-6.8-5-4.9 6.9-1z',
	bookmark: 'M6 3h12v18l-6-4-6 4z',
	logout: 'M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4M16 17l5-5-5-5M21 12H9',
	check: 'M20 6 9 17l-5-5',
	left: 'm15 18-6-6 6-6',
	right: 'm9 18 6-6-6-6',
	alert: 'M12 9v4M12 17h.01M10.3 3.9 1.8 18a2 2 0 0 0 1.7 3h17a2 2 0 0 0 1.7-3L13.7 3.9a2 2 0 0 0-3.4 0z'
};
const icon = (name, size = 18) =>
	`<svg class="icon" width="${size}" height="${size}" viewBox="0 0 24 24" aria-hidden="true"><path d="${ICONS[name]}"/></svg>`;

const $ = (selector, root = document) => root.querySelector(selector);
const $$ = (selector, root = document) => [...root.querySelectorAll(selector)];
const plural = (n, one, many = `${one}s`) => `${n} ${n === 1 ? one : many}`;
const escapeHTML = (s) => s.replace(/[&<>"]/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' })[c]);
const rate = (n) => (n >= 1 || n === 0 ? `${n.toFixed(n ? 1 : 0)} MB/s` : `${Math.round(n * 1000)} KB/s`);
const titleHref = (kind, id) => `${kind}.html?id=${id}`;

/* ---------- drawing without losing the user's place ---------- */

/** Identifies a control across redraws. */
const keyOf = (el) => el?.dataset?.key ?? (el?.dataset?.act ? `${el.dataset.act} ${el.dataset.arg ?? ''}` : el?.getAttribute?.('href'));
const findKey = (key, root = document) => key && $$('a, button, select, input', root).find((el) => keyOf(el) === key);

/** Moves focus to the control with this key, else to the page heading. */
function focusKey(key, root) {
	const target = findKey(key, root) ?? $('main h1');
	if (target.matches('h1')) target.tabIndex = -1;
	target.focus({ preventScroll: true });
}

/** Replaces el's content, keeping keyboard focus and sideways scroll. */
function render(el, html) {
	const focused = el.contains(document.activeElement) ? keyOf(document.activeElement) : null;
	const scrolls = $$('[data-strip]', el).map((s) => s.scrollLeft);
	el.innerHTML = html;
	$$('[data-strip]', el).forEach((s, i) => (s.scrollLeft = scrolls[i] ?? 0));
	if (focused) focusKey(focused, el);
}

/** Scrolls a sideways strip so its selected item is visible. */
function revealSelected(strip) {
	const el = $('[aria-pressed="true"], [aria-current]', strip);
	if (el) strip.scrollLeft = el.offsetLeft - (strip.clientWidth - el.offsetWidth) / 2;
}

/** Keeps the view in the URL so Back and reload return to it. Empty values are left out. */
function keepInURL(values) {
	const next = new URLSearchParams(location.search);
	for (const [key, value] of Object.entries(values)) value ? next.set(key, value) : next.delete(key);
	const text = next.toString();
	history.replaceState(null, '', `${location.pathname}${text ? `?${text}` : ''}${location.hash}`);
}

/* ---------- artwork ---------- */

/** Draws a title's stand-in poster (2:3, with lettering) or backdrop (16:9). */
function artwork(item, wide = false) {
	const [motif, sky, mid, fore] = item.art;
	const w = wide ? 640 : 200;
	const h = wide ? 360 : 300;
	const line = (y, amp, n) => {
		let d = `M0 ${y}`;
		const step = w / n;
		for (let i = 0; i < n; i++) d += ` q${step / 2} ${i % 2 ? amp : -amp} ${step} 0`;
		return `${d} V${h} H0Z`;
	};
	const n = wide ? 6 : 2;
	const cx = wide ? w * 0.7 : w * 0.6;
	const shapes = {
		waves: () => `<circle cx="${cx}" cy="${h * 0.3}" r="${h * 0.12}" fill="${fore}"/>` +
			[0.48, 0.6, 0.72, 0.84].map((y, i) => `<path d="${line(h * y, 14 + i * 3, n + i)}" fill="${mid}" opacity="${0.35 + i * 0.2}"/>`).join(''),
		hills: () => `<circle cx="${cx}" cy="${h * 0.34}" r="${h * 0.15}" fill="${mid}" opacity=".75"/>` +
			`<path d="${line(h * 0.58, 60, n)}" fill="${mid}"/><path d="${line(h * 0.76, 46, n + 1)}" fill="${fore}"/>`,
		trees: () => {
			let out = `<circle cx="${cx}" cy="${h * 0.3}" r="${h * 0.13}" fill="${mid}" opacity=".6"/>`;
			const count = wide ? 17 : 6;
			for (let i = 0; i < count; i++) {
				const x = (i + 0.5) * (w / count);
				const top = h * (0.3 + ((i * 37) % 23) / 80);
				out += `<path d="M${x} ${top} l${h * 0.075} ${h * 0.62} h${-h * 0.15}z" fill="${i % 3 ? fore : mid}"/>`;
			}
			return `${out}<path d="${line(h * 0.86, 14, n)}" fill="${fore}"/>`;
		},
		towers: () => {
			let out = '';
			const count = wide ? 14 : 5;
			for (let i = 0; i < count; i++) {
				const bw = w / count;
				const top = h * (0.25 + ((i * 53) % 31) / 75);
				out += `<rect x="${i * bw}" y="${top}" width="${bw - 3}" height="${h}" fill="${mid}" opacity="${0.55 + (i % 3) * 0.2}"/>`;
				for (let j = 0; j < 7; j++) if ((i * 5 + j * 3) % 4 === 0) out += `<rect x="${i * bw + bw * 0.3}" y="${top + 14 + j * 24}" width="${bw * 0.25}" height="9" fill="${fore}"/>`;
			}
			return out;
		},
		orbit: () => [0.42, 0.32, 0.22].map((r) => `<ellipse cx="${cx}" cy="${h * 0.42}" rx="${h * r}" ry="${h * r * 0.45}" fill="none" stroke="${mid}" stroke-width="2.5" transform="rotate(-24 ${cx} ${h * 0.42})"/>`).join('') +
			`<circle cx="${cx}" cy="${h * 0.42}" r="${h * 0.11}" fill="${fore}"/><circle cx="${cx - h * 0.25}" cy="${h * 0.52}" r="${h * 0.028}" fill="${fore}"/>`,
		rays: () => {
			let out = '';
			for (let i = 0; i < 12; i++) out += `<path d="M${cx} ${h * 0.45} L${cx - w * 0.09} ${-h} L${cx + w * 0.09} ${-h}Z" fill="${mid}" opacity=".7" transform="rotate(${i * 30} ${cx} ${h * 0.45})"/>`;
			return `${out}<circle cx="${cx}" cy="${h * 0.45}" r="${h * 0.12}" fill="${fore}"/>`;
		}
	};
	return `<svg class="artwork" viewBox="0 0 ${w} ${h}" preserveAspectRatio="xMidYMid slice" aria-hidden="true"><rect width="${w}" height="${h}" fill="${sky}"/>${shapes[motif]()}</svg>` +
		(wide ? '' : `<span class="lettering" aria-hidden="true">${item.title}</span>`);
}

/* ---------- small pieces ---------- */

const badge = (label, tone = 'neutral') => `<span class="badge ${tone}">${label}</span>`;
const rating = (value) => `<span class="rating">${icon('star', 13)}<span class="visually-hidden">Rated </span>${value.toFixed(1)}</span>`;
const progress = (value, label, tone = 'info') =>
	`<span class="progress ${tone}" role="progressbar" aria-label="${label}" aria-valuenow="${Math.round(value)}" aria-valuemin="0" aria-valuemax="100"><span style="width:${value}%"></span></span>`;

/** A button for ACTIONS[act]. key keeps focus in place when the button changes role. */
const button = (label, act, arg = '', { cls = '', key = '', name = '', extra = '' } = {}) =>
	`<button class="btn ${cls}" data-act="${act}" data-arg="${arg}" ${key ? `data-key="${key}"` : ''} ${name ? `aria-label="${name}"` : ''} ${extra}>${label}</button>`;
const iconButton = (name, label, act, arg = '') => `<button class="icon-btn" data-act="${act}" data-arg="${arg}" aria-label="${label}" title="${label}">${icon(name)}</button>`;

/** "Get …" for a target, or a busy version of it while it is searched or waits for the VPN. */
function getButton(label, target, options = {}) {
	const request = pending(target);
	if (request === 'waiting') return button('Waiting for VPN', 'get', target, { ...options, extra: 'aria-disabled="true"' }) + (state.waiting.includes(target) ? button('Cancel', 'cancel-waiting', target, { cls: 'quiet sm', name: `Cancel the search for ${targetTitle(target)}` }) : '');
	return request
		? button('<span class="spinner" aria-hidden="true"></span>Searching…', 'get', target, { ...options, extra: 'aria-disabled="true"' })
		: button(label, 'get', target, options);
}

/** What an active download is doing, in the same words everywhere. */
function activity(d) {
	if (d.status === 'importing') return 'Importing';
	if (state.vpnDown) return 'Stopped, VPN is down';
	if (d.status === 'queued') return 'Starting';
	return d.paused ? 'Paused' : `${rate(d.down)} · ${d.eta} left`;
}
/** The same for a download that is seeding; live uploads stand out. */
function seedingActivity(d) {
	if (state.vpnDown) return '<span>Stopped, VPN is down</span>';
	return d.up ? `<span class="live">↑ ${rate(d.up)} to ${plural(d.peers, 'peer')}</span>` : '<span>Idle</span>';
}
const activityTone = (d) => (d.status === 'importing' ? 'success' : isMoving(d) ? 'info' : 'neutral');
const downloadName = (d) => `${find(d.kind, d.item).title}${d.episodes ? ` ${episodeCode(d.season, d.episodes)}` : ''}`;
const downloadProgress = (d) => progress(d.percent, `${downloadName(d)} progress`, activityTone(d));
const pauseButton = (d) =>
	d.status === 'importing' ? '' : iconButton(d.paused ? 'play' : 'pause', `${d.paused ? 'Resume' : 'Pause'} ${downloadName(d)}`, 'pause', d.id);

/**
 * A poster card. Posters only carry what needs attention (failed, missing) or
 * is under way; complete titles stay clean. On discover pages they show
 * whether you own the title instead.
 */
function posterCard(kind, item, { discover = false } = {}) {
	const c = tally(kind, item);
	const active = downloadsOf(kind, item).filter(isActive);
	let corner = '';
	let strip = '';
	const sub = [item.year];
	if (discover) {
		const complete = c.have && c.have === c.out;
		if (complete) corner = `<span class="corner owned">${icon('check', 14)}</span>`;
		else if (item.owned) corner = `<span class="corner tracked">${icon('bookmark', 14)}</span>`;
		sub.push(item.out ? `Out ${item.out}` : !item.owned ? item.genres[0] : complete ? 'In library' : c.downloading ? 'Downloading' : c.failed ? 'Failed' : c.missing ? 'In library, missing' : 'In library');
	} else {
		if (c.failed) corner = '<span class="corner failed">Failed</span>';
		else if (c.unmatched) corner = '<span class="corner missing">Match files</span>';
		else if (c.missing) corner = `<span class="corner missing">${kind === 'show' ? `${c.missing} missing` : 'Missing'}</span>`;
		if (active.length) {
			const [d] = active;
			const text = kind === 'show' ? active.every((x) => x.paused) ? `${c.downloading} paused` : plural(c.downloading, 'episode') : d.status === 'importing' ? 'Importing' : d.paused ? `Paused at ${d.percent}%` : `${item.file ? 'Replacing, ' : ''}${d.percent}%`;
			const percent = active.reduce((sum, x) => sum + x.percent, 0) / active.length;
			strip = `<span class="under-way"><span>${icon('download', 12)}${text}</span>${progress(percent, `${item.title} download`, activityTone(d))}</span>`;
		}
		const next = kind === 'show' && nextEpisode(item);
		if (next && c.have === c.out) sub.push(`Next ${next.date}`);
		else if (kind === 'show') sub.push(`${c.have}/${c.out} episodes`);
		else if (c.upcoming) sub.push(`Out ${item.out}`);
		else if (item.file) sub.push(item.file.quality.split('-')[1]);
		if (!item.monitored) sub.push('Unmonitored');
		if (c.missing && state.noRelease.includes(`${kind}:${item.id}`)) sub.splice(0, sub.length, 'Nothing acceptable');
	}
	return `<a class="poster-card" href="${titleHref(kind, item.id)}">
		<span class="poster">${artwork(item)}${corner}${strip}</span>
		<span class="name">${item.title}</span><span class="sub">${sub.join(' · ')}</span></a>`;
}

/* ---------- toasts and dialogs ---------- */

/**
 * A message that is also read out, one at a time. link is optional:
 * { href, label }, or { act, arg, label } for an action.
 */
function toast(message, link) {
	const el = document.createElement('div');
	el.className = 'toast';
	el.innerHTML = `<span>${message}</span>${!link ? '' : link.href ? `<a href="${link.href}">${link.label}</a>` : button(link.label, link.act, link.arg, { cls: 'sm' })}<button class="icon-btn" data-dismiss aria-label="Dismiss message">${icon('x', 16)}</button>`;
	$('[data-dismiss]', el).addEventListener('click', () => {
		el.remove();
		focusKey(null);
	});
	$('.toasts').replaceChildren(el);
	const expire = () => (el.matches(':hover, :focus-within') ? setTimeout(expire, 2000) : el.remove());
	setTimeout(expire, 6000);
}

/** Reads text out without showing it, e.g. how many results a filter left. */
function announce(text) {
	$('#announcer').textContent = text;
}

/** Opens a modal that closes on ✕, Escape or a click outside, then returns focus to its opener. */
function openDialog(title, body, footer = '', cls = '') {
	const opener = keyOf(document.activeElement);
	const dialog = document.createElement('dialog');
	dialog.className = cls;
	dialog.setAttribute('aria-labelledby', 'dialog-title');
	dialog.innerHTML = `<header class="dialog-head"><h2 id="dialog-title">${title}</h2><button class="icon-btn" data-close aria-label="Close">${icon('x')}</button></header>
		${body}${footer ? `<footer class="dialog-foot"><button class="btn" data-close>Cancel</button>${footer}</footer>` : ''}`;
	document.body.append(dialog);
	dialog.addEventListener('click', (e) => {
		if (e.target === dialog || e.target.closest('[data-close]')) dialog.close();
	});
	dialog.addEventListener('close', () => {
		dialog.remove();
		focusKey(opener);
	});
	dialog.showModal();
	return dialog;
}

/** Asks before something that cannot be undone. onconfirm gets the dialog. */
function confirmDialog(title, body, label, onconfirm) {
	const dialog = openDialog(title, `<div class="dialog-body">${body}</div>`, `<button class="btn danger" data-confirm>${label}</button>`, 'narrow');
	$('[data-confirm]', dialog).addEventListener('click', () => {
		onconfirm(dialog);
		dialog.close();
	});
}

const toggle = (id, label, checked, attributes = '') =>
	`<label class="toggle" for="${id}"><span>${label}</span><input class="switch" id="${id}" type="checkbox" ${checked ? 'checked' : ''} ${attributes}></label>`;

function openAddDialog(kind, item) {
	const seasons = kind === 'show'
		? `<label class="field"><span>Seasons to get</span><select id="add-seasons"><option value="all">All ${item.seasons > 1 ? item.seasons : ''} seasons and new episodes</option>${item.seasons > 1 ? '<option value="latest">Latest season and new episodes</option>' : ''}<option value="future">New episodes only</option></select></label>`
		: '';
	const dialog = openDialog(
		`Add ${item.title}`,
		`<div class="dialog-body">
			<label class="field"><span>Folder</span><select id="add-folder">${FOLDERS[kind].map((f) => `<option>${f.path} (${f.free})</option>`).join('')}</select></label>
			${seasons}
			${item.out ? `<p class="small">${item.title} isn’t out yet. arrd starts looking on ${item.out}, when the digital release is expected.</p>` : toggle('add-search', 'Search for it now', true)}
			${item.out ? '' : '<p class="small muted">arrd keeps checking your indexers for anything that’s missing until you turn monitoring off.</p>'}</div>`,
		'<button class="btn primary" data-confirm>Add to library</button>',
		'narrow'
	);
	$('[data-confirm]', dialog).addEventListener('click', () => {
		const pick = $('#add-seasons', dialog)?.value;
		const skip = pick === 'latest' ? seasonNumbers(item).slice(0, -1) : pick === 'future' ? seasonNumbers(item) : [];
		Object.assign(item, { owned: true, monitored: true, skip, only: undefined, have: kind === 'show' ? {} : undefined });
		const search = $('#add-search', dialog)?.checked && pick !== 'future';
		changed();
		dialog.close();
		const added = `Added ${item.title}.${item.out ? ` arrd starts looking on ${item.out}.` : ''}`;
		if (search) getBest([`${kind}:${item.id}`], (...result) => reportSearch(...result, added));
		else toast(added);
	});
}

/* ---------- actions ---------- */

/** A download in few words: title, quality and release group. */
const shortRelease = (d) => `${downloadName(d)} · ${d.quality} · ${d.release.split('-').at(-1)}`;

/** Says how a search went. intro is an optional first sentence. */
function reportSearch(started, nothing, waiting, intro = '') {
	if (!started.length && !nothing.length && !waiting.length) return intro ? toast(intro) : undefined;
	if (waiting.length) return toast(`${intro} ${state.waiting.length === 1 ? `The search for ${targetTitle(waiting[0])} starts when the VPN is back` : `${state.waiting.length} searches are waiting for the VPN`}.`);
	const view = { href: 'downloads.html', label: started.length === 1 ? 'View download' : 'View downloads' };
	const none = nothing.length ? `No acceptable release for ${nothing.map((i) => i.title).join(', ')}.` : '';
	if (started.length === 1) toast(`${intro} Downloading ${shortRelease(started[0])}. ${none}`, view);
	else if (started.length) toast(`${intro} Started ${started.length} downloads. ${none}`, view);
	else toast(`${intro} ${none}`);
}

const ACTIONS = {
	toast: (message) => toast(message),
	sources: (target) => openSources(target),
	'own-release': () => openOwnRelease(),
	get: (target) => getBest([target], reportSearch),
	'cancel-waiting'(target) {
		cancelWaiting([target]);
		$(`[data-act="get"][data-arg="${target}"]`)?.focus({ preventScroll: true });
		toast(`Cancelled the search for ${targetTitle(target)}`);
	},
	'check-feeds': () => toast(state.vpnDown ? 'Can’t check for new releases while the VPN is disconnected' : 'Checking your indexers for new releases…'),
	'test-indexer': (result) => toast(state.vpnDown ? 'Can’t test indexers while the VPN is disconnected' : result),
	pause(id) {
		const paused = togglePause([Number(id)]);
		announce(`${downloadName(download(id))} ${paused ? 'paused' : 'resumed'}`);
	},
	'pause-all'() {
		announce(togglePause(activeDownloads().map((d) => d.id)) ? 'All downloads paused' : 'All downloads resumed');
	},
	add(target) {
		const { kind, item } = parseTarget(target);
		openAddDialog(kind, item);
	},
	monitor(target) {
		const { type, item, season } = parseTarget(target);
		let on;
		if (type === 'season') {
			on = !isWanted(item, season);
			// Single episodes stay listed, so switching the season off again returns to them.
			if (item.only) item.only = on ? [...item.only, String(season)] : item.only.filter((x) => x !== String(season));
			else item.skip = on ? item.skip.filter((s) => s !== season) : [...(item.skip ?? []), season];
		} else {
			on = item.monitored = !item.monitored;
		}
		changed();
		toast(on ? `arrd will look for ${targetTitle(target)} automatically` : `arrd won’t look for ${targetTitle(target)} any more`);
	},
	'monitor-all'(target) {
		const { item } = parseTarget(target);
		Object.assign(item, { monitored: true, only: undefined, skip: undefined });
		changed();
		toast(`arrd will look for every episode of ${item.title}`);
	},
	'remove-download'(id) {
		const d = download(id);
		const item = find(d.kind, d.item);
		const hasFiles = d.episodes ? d.episodes.some((e) => statusOf('show', item, d.season, e).status === 'have') : Boolean(item.file);
		const after = hasFiles || d.status === 'imported' ? 'Files already in your library are kept.' : `${item.title} stays in your library, so arrd may look for it again while it’s monitored.`;
		confirmDialog('Remove download?', `<p>${isActive(d) ? 'This stops' : isSeeding(d) ? 'This stops seeding' : 'This forgets'} <span class="mono">${d.release}</span>. ${after}</p>${toggle('delete-data', 'Also delete the downloaded data', false)}`, 'Remove', (dialog) => {
			const deleted = $('#delete-data', dialog).checked;
			removeDownload(id);
			toast(`Removed the download${deleted ? ' and its data' : ''}`);
		});
	},
	dismiss(id) {
		const name = downloadName(download(id));
		removeDownload(id);
		toast(`Dismissed. ${name} is back to missing.`);
	},
	delete(target) {
		const { kind, item } = parseTarget(target);
		const active = downloadsOf(kind, item).filter(isActive).length;
		confirmDialog(`Remove ${item.title}?`, `<p>It’s removed from your library and arrd stops looking for it. Files on disk are not deleted.${active ? ` ${plural(active, 'active download')} will be stopped.` : ''}</p>`, 'Remove from library', () => {
			removeTitle(kind, item);
			toast(`Removed ${item.title} from your library`);
		});
	},
	reconnect() {
		const targets = state.waiting;
		Object.assign(state, { vpnDown: false, waiting: [] });
		startQueued();
		changed();
		if (targets.length) getBest(targets, (...result) => reportSearch(...result, 'VPN connected.'));
		else toast('VPN connected. Downloads and searches are running again.');
	},
	shelf(arg, el) {
		const [direction, id] = arg.split(':');
		const strip = document.getElementById(id);
		strip.scrollBy({ left: Number(direction) * strip.clientWidth * 0.8, behavior: 'smooth' });
	}
};

document.addEventListener('click', (e) => {
	const el = e.target.closest('[data-act]');
	if (el && el.getAttribute('aria-disabled') !== 'true') {
		ACTIONS[el.dataset.act](el.dataset.arg, el);
		// The control may be gone now (a message's button, say): don't drop keyboard focus.
		if (document.activeElement === document.body) focusKey(null);
	}
});

/* ---------- shelves ---------- */

let shelves = 0;
function shelf(title, cards) {
	const id = `shelf-${shelves++}`;
	return `<section class="section" aria-label="${title}"><div class="section-head"><h2>${title}</h2>
		<span class="arrows">${iconButton('left', `Scroll ${title} back`, 'shelf', `-1:${id}`)}${iconButton('right', `Scroll ${title} forward`, 'shelf', `1:${id}`)}</span></div>
		<div class="shelf" id="${id}" data-strip>${cards}</div></section>`;
}

/* ---------- title pages ---------- */

function hero(kind, item, status, actions) {
	const facts = [item.year, item.runtime, item.network, item.genres.join(', ')].filter(Boolean).map((f) => `<span>${f}</span>`).join('');
	return `<div class="hero-art">${artwork(item, true)}</div>
		<div class="hero-body">
			<h1>${item.title}</h1>
			<div class="facts">${item.rating ? rating(item.rating) : ''}<span class="cert">${item.cert}</span>${facts}</div>
			<p>${item.overview}</p>
			${status ? `<div class="hero-status">${status}</div>` : ''}
			<div class="actions">${actions}</div>
		</div>`;
}

const monitorButton = (target, on, name) => button(`${icon('bookmark')}${on ? 'Monitored' : 'Monitor'}`, 'monitor', target, { name: `Monitor ${name}`, extra: `aria-pressed="${on}"` });

/** The ways out of a failed download. */
function retryButtons(d) {
	const target = d.kind === 'movie' ? `movie:${d.item}` : `episode:${d.item}:${d.season}:${d.episodes[0]}`;
	return getButton('Get next best', target, { cls: 'primary', key: 'primary' }) + button('Choose another…', 'sources', target) + button('Dismiss', 'dismiss', d.id, { cls: 'quiet', name: `Dismiss ${downloadName(d)}` });
}

const matchHref = (d) => `match.html?id=${d.id}`;
/** What still needs you: files without a match, and files that share one. */
function filesToCheck(d) {
	const picks = d.files.map((f) => f.pick).filter((p) => p && p !== 'none');
	const shared = new Set(picks.filter((p, i) => picks.indexOf(p) !== i));
	return d.files.filter((f) => !f.pick || shared.has(f.pick));
}
function matchReason(d) {
	const open = filesToCheck(d).length;
	return open ? `${open} of ${plural(d.files.length, 'file')} ${open === 1 ? 'needs' : 'need'} you to say which episode ${open === 1 ? 'it is' : 'they are'}.` : 'Every file is matched and ready to import.';
}
const matchButton = (d) => `<a class="btn primary" data-key="match-${d.id}" href="${matchHref(d)}">Match files…</a>`;

/** Asks for help with a finished download. */
const matchCallout = (d) => `<div class="callout" role="group" aria-label="Files to match">${icon('alert', 20)}<div>
	<strong>A download needs your help</strong>
	<p>${matchReason(d)}</p><p class="mono muted">${escapeHTML(d.release)}</p>
	<div class="actions">${matchButton(d)}${button('Remove…', 'remove-download', d.id, { cls: 'quiet', name: `Remove ${downloadName(d)}` })}</div></div></div>`;

/** Explains failed downloads and offers the way out. */
const failureCallout = (d) => `<div class="callout danger" role="group" aria-label="Failed download">${icon('alert', 20)}<div>
	<strong>${d.episodes ? `${episodeCode(d.season, d.episodes)} failed` : 'The download failed'}</strong>
	<p>${d.error}</p><p class="mono muted">${d.release}</p>
	<div class="actions">${retryButtons(d)}</div></div></div>`;

const nothingFoundCallout = (target) => `<div class="callout" role="group" aria-label="Search result">${icon('search', 20)}<div>
	<strong>Nothing good enough yet</strong>
	<p>Releases exist, but none fit your quality settings. arrd keeps checking while this is monitored.</p>
	<div class="actions">${button('See what was rejected…', 'sources', target)}<a class="btn" href="settings.html#quality">Quality settings</a></div></div></div>`;

/* ---------- page shell ---------- */

const NAV = [
	['movies', 'discover.html', 'film', 'Movies'],
	['shows', 'discover.html?kind=shows', 'tv', 'Shows'],
	['library', 'index.html', 'folder', 'Library'],
	['downloads', 'downloads.html', 'download', 'Downloads'],
	['settings', 'settings.html', 'settings', 'Settings']
];

const vpnStatus = () => `<a class="vpn ${state.vpnDown ? 'down' : ''}" href="settings.html#vpn">${icon('shield', 16)}<span>${state.vpnDown ? 'VPN disconnected' : 'VPN connected'}</span></a>`;
const speeds = () => `<span class="speed"><span>↓ ${rate(totalSpeed('down'))}</span><span>↑ ${rate(totalSpeed('up'))}</span></span>`;

/**
 * Draws navigation and banner around the page, then the page itself, now and
 * after every change. current() names the navigation entry to highlight.
 */
function startPage(draw, current = () => document.body.dataset.page) {
	document.body.insertAdjacentHTML('afterbegin', `<a class="skip" href="#content">Skip to content</a><aside class="sidebar"></aside>`);
	document.body.insertAdjacentHTML('beforeend', `<div class="toasts" role="status"></div><div id="announcer" class="visually-hidden" role="status"></div>`);
	const main = $('main');
	main.id = 'content';
	main.tabIndex = -1;
	main.insertAdjacentHTML('beforebegin', '<div class="banner-slot"></div>');
	const drawAll = () => {
		const active = activeDownloads().length;
		const attention = failedDownloads().length + unmatchedDownloads().length;
		const page = current();
		const label = `Downloads, ${active} active${attention ? `, ${attention} need attention` : ''}`;
		render($('.sidebar'), `<a class="brand" href="index.html">arrd</a>
			<nav aria-label="Main">${NAV.map(([key, href, name, text]) => `<a href="${href}" ${key === page ? 'aria-current="page"' : ''} ${key === 'downloads' ? `aria-label="${label}"` : ''}>${icon(name)}<span>${text}</span>${key === 'downloads' ? `<span class="counts" aria-hidden="true">${attention ? `<b class="count failed">${icon('alert', 11)}${attention}</b>` : ''}${active ? `<b class="count">${active}</b>` : ''}</span>` : ''}</a>`).join('')}</nav>
			<div class="side-foot">${vpnStatus()}${speeds()}<button data-act="toast" data-arg="Log out isn’t part of the mockup">${icon('logout', 16)}Log out</button></div>`);
		render($('.banner-slot'), state.vpnDown ? `<div class="banner" role="alert">${icon('alert')}<span><strong>Downloads and searches stopped.</strong> <a href="settings.html#vpn">The VPN is disconnected</a><span class="more">, and arrd sends nothing outside it</span>.</span>${button('Reconnect', 'reconnect', '', { cls: 'sm' })}</div>` : '');
		shelves = 0;
		draw();
	};
	document.addEventListener('statechange', drawAll);
	// Browsers leave a half-visible item in a sideways strip where it is when you tab to it.
	document.addEventListener('focusin', ({ target }) => {
		if (target.matches(':focus-visible') && target.closest('.shelf, .filter-row, .seasons')) target.scrollIntoView({ block: 'nearest', inline: 'nearest' });
	});
	// Back may restore a page frozen before later changes.
	addEventListener('pageshow', (e) => {
		if (!e.persisted) return;
		state = loadState();
		drawAll();
	});
	drawAll();
	// Started here only so a download queued on the last page is saved as running.
	save();
}
