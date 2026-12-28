// The release picker: search text, filters, and the searching, failed-indexer
// and no-results states. Results are generated from the search text.

const QUALITIES = [
	// [release suffix, quality, resolution, typical size in GB]
	['1080p.BluRay.x264', 'Bluray-1080p', 1080, 11.4],
	['1080p.WEB-DL.H264', 'WEBDL-1080p', 1080, 6.1],
	['720p.BluRay.x264', 'Bluray-720p', 720, 4.6],
	['720p.WEB-DL.H264', 'WEBDL-720p', 720, 2.8],
	['2160p.WEB-DL.H265', 'WEBDL-2160p', 2160, 21.7],
	['480p.DVDRip.XviD', 'DVD-480p', 480, 1.1]
];
const GROUPS = ['QUILL', 'MOSS', 'FERN', 'LuMEN', 'PIKA'];
const INDEXERS = ['Example Site', 'Sample Tracker', 'Demo Index'];

/** 28 made-up releases for a search, best match first. */
function makeReleases(text, target) {
	const { item } = parseTarget(target);
	const failed = failedDownloads().map((d) => d.release);
	const base = text.trim().replace(/\s+/g, '.');
	const releases = [];
	for (let i = 0; i < 28; i++) {
		const [suffix, quality, resolution, size] = QUALITIES[i % QUALITIES.length];
		const name = `${base}.${suffix}-${GROUPS[(i + Math.floor(i / 6)) % GROUPS.length]}`;
		const days = 1 + ((i * 11) % 40);
		let why = resolution > 1080 ? 'Above your maximum resolution (1080p)' : resolution < 720 ? 'Below your minimum resolution (720p)' : '';
		if (!why && item.onlyRejected) why = 'No seeders';
		releases.push({ name, quality, resolution, size: Number((size * (0.85 + (i % 5) * 0.08)).toFixed(1)), seeders: why === 'No seeders' ? 0 : 12 + ((i * 67) % 380), indexer: INDEXERS[i % 2], days, why });
	}
	for (const name of failed) {
		if (!name.startsWith(base)) continue;
		const known = releases.find((r) => r.name === name);
		const mark = { why: 'This release failed before: no video file found', failedBefore: true };
		if (known) Object.assign(known, mark);
		else releases.splice(3, 0, { name, quality: 'WEBDL-1080p', resolution: 1080, size: 7.2, seeders: 57, indexer: INDEXERS[1], days: 2, ...mark });
	}
	return releases.sort((a, b) => Boolean(a.why) - Boolean(b.why) || b.resolution - a.resolution || b.seeders - a.seeders);
}

const RELEASE_SORTS = {
	rank: ['Best match', () => 0],
	quality: ['Best quality', (a, b) => b.resolution - a.resolution || b.size - a.size],
	seeders: ['Most seeders', (a, b) => b.seeders - a.seeders],
	size: ['Largest', (a, b) => b.size - a.size],
	age: ['Newest', (a, b) => a.days - b.days]
};

/** Says what grabbing will change beyond starting a download, or ''. */
function consequences(text) {
	const target = parseTarget(text);
	const { type, kind, item, season, episode } = target;
	if (type === 'collection') return '';
	if (kind === 'movie' && item.out) return `${item.title} isn’t out until ${item.out}. Copies that turn up before then are usually fake or filmed in a cinema.`;
	if (!item.owned) {
		const folder = FOLDERS[kind][0].path;
		if (kind === 'movie') return `Grabbing one adds ${item.title} to your library, in ${folder}.`;
		return `Grabbing one adds ${item.title} to your library, in ${folder}, and monitors only ${type === 'season' ? `season ${season}` : episodeCode(season, [episode])}.`;
	}
	const notes = [];
	if (kind === 'movie') {
		if (item.file) notes.push(`Replaces the ${item.file.quality} file you have, once the new one is imported.`);
	} else {
		const have = targetEpisodes(target).filter((e) => statusOf('show', item, season, e).status === 'have').length;
		if (have) notes.push(type === 'season' ? `Includes ${plural(have, 'episode')} you already have; those files are replaced once the new ones are imported.` : 'Replaces the file you have, once the new one is imported.');
	}
	for (const d of activeDownloads().filter((x) => overlaps(x, kind, item, season, targetEpisodes(target)))) notes.push(`Replaces the ${d.paused ? 'paused' : 'current'} ${d.episodes ? `${episodeCode(d.season, d.episodes)} ` : ''}download.`);
	return notes.join(' ');
}

/** Grabs a release picked by hand and says what happened. */
function startGrab(target, release) {
	const { kind, item, type, season, episode } = parseTarget(target);
	const isNew = !item.owned;
	const d = grab(target, release);
	changed();
	if (isNew && kind === 'show') toast(`Added ${item.title}. Only ${type === 'season' ? `season ${season}` : episodeCode(season, [episode])} is monitored.`, { act: 'monitor-all', arg: `show:${item.id}`, label: 'Monitor all' });
	else toast(`${isNew ? `Added to ${FOLDERS.movie[0].path}. ` : ''}${state.vpnDown ? `${downloadName(d)} starts when the VPN is back` : `Downloading ${shortRelease(d)}`}`, { href: 'downloads.html', label: 'View download' });
}

function openSources(target) {
	const original = targetQuery(target);
	const view = { text: original, results: null, retrying: false, indexerDown: true, blocked: false, rejected: false, quality: '', indexer: '', sort: 'rank' };
	const dialog = openDialog(
		`Choose a release · ${targetTitle(target)}`,
		`<form class="search-row" role="search">
			<label class="search">${icon('search', 16)}<span class="visually-hidden">Search indexers for</span><input type="search" value="${escapeHTML(original)}"></label>
			<button class="btn">Search</button>
		</form>
		${consequences(target) ? `<p class="consequences">${consequences(target)}</p>` : ''}
		<div class="filters"></div>
		<div class="results" tabindex="-1"></div>
		<p class="own-row"><span class="muted">Have your own?</span><button class="btn sm" data-own>Add a magnet or .torrent…</button></p>`,
		'',
		'picker'
	);
	const input = $('input', dialog);

	function search() {
		view.text = input.value.trim();
		view.results = null;
		view.blocked = state.vpnDown;
		draw();
		if (view.blocked) return;
		setTimeout(() => {
			if (!dialog.isConnected) return;
			// Text that no longer names the title finds nothing.
			const related = view.text.toLowerCase().startsWith(original.toLowerCase().split(' ').slice(0, 2).join(' '));
			view.results = related ? makeReleases(view.text, target) : [];
			view.rejected = related && view.results.every((r) => r.why);
			draw();
			announce(view.results.length ? `${view.results.length} releases found` : 'No releases found');
		}, 1100);
	}

	const options = (label, key, values) =>
		`<label class="select-label"><span class="visually-hidden">${label}</span><select data-key="filter-${key}" data-filter="${key}"><option value="">${label}: any</option>${values.map((v) => `<option ${view[key] === v ? 'selected' : ''}>${v}</option>`).join('')}</select></label>`;

	function draw() {
		const all = view.results ?? [];
		const rejected = all.filter((r) => r.why).length;
		const rows = all
			.filter((r) => (view.rejected || !r.why) && (!view.quality || r.quality === view.quality) && (!view.indexer || r.indexer === view.indexer))
			.sort(RELEASE_SORTS[view.sort][1]);
		const isBest = (r) => r === all[0] && !r.why;
		const unique = (key) => [...new Set(all.map((r) => r[key]))].sort();
		render($('.filters', dialog), all.length
			? `<p class="count-line">Showing ${rows.length} of ${all.length}${view.rejected ? '' : `, ${rejected} rejected hidden`}</p>
				<div class="toolbar"><button class="chip" data-key="rejected" data-rejected aria-pressed="${view.rejected}">Show rejected<b>${rejected}</b></button>
				${options('Quality', 'quality', unique('quality'))}${options('Indexer', 'indexer', unique('indexer'))}
				<label class="select-label">Sort <select data-key="sort" data-filter="sort">${Object.entries(RELEASE_SORTS).map(([key, [label]]) => `<option value="${key}" ${view.sort === key ? 'selected' : ''}>${label}</option>`).join('')}</select></label></div>`
			: '');
		const warning = view.results && view.indexerDown
			? `<div class="notice">${icon('alert', 16)}<span>Demo Index didn’t answer within 30 seconds, so its releases aren’t listed.</span><button class="btn sm" data-key="retry" data-retry ${view.retrying ? 'aria-disabled="true"' : ''}>${view.retrying ? 'Retrying…' : 'Retry'}</button></div>`
			: '';
		let body;
		if (view.blocked) body = `<div class="empty">${icon('shield', 28)}<strong>Can’t search while the VPN is disconnected</strong><p>The search starts by itself once it’s back.</p>${button('Reconnect', 'reconnect', '', { cls: 'primary' })}</div>`;
		else if (!view.results) body = `<div class="empty"><span class="spinner" aria-hidden="true"></span><p>Searching ${INDEXERS.length} indexers…</p></div>`;
		else if (!all.length) body = `<div class="empty"><strong>No releases found for “${escapeHTML(view.text)}”</strong><p>Try fewer words, or go back to the original search.</p><button class="btn" data-key="restore" data-restore>Search for “${escapeHTML(original)}”</button></div>`;
		else if (!rows.length) body = '<div class="empty"><strong>No releases match these filters</strong><button class="btn" data-key="clear" data-clear>Clear filters</button></div>';
		else body = `<ul class="releases">${rows.map((r, i) => `<li class="${r.why ? 'rejected' : ''}"><div class="release-main">
				<span class="release-name">${escapeHTML(r.name)}</span>
				<span class="facts">${badge(r.quality, r.why ? 'neutral' : 'success')}${isBest(r) ? badge('Best match', 'info') : ''}${r.failedBefore ? badge('Failed before', 'danger') : ''}<span>${r.size} GB</span><span>${plural(r.seeders, 'seeder')}</span><span>${r.indexer}</span><span>${r.days === 1 ? 'Yesterday' : `${r.days} days ago`}</span></span>
				${r.why ? `<span class="why">${r.why}</span>` : ''}</div>
				<button class="btn sm ${isBest(r) ? 'primary' : ''}" data-grab="${i}" aria-label="${r.why ? 'Grab anyway' : 'Grab'}: ${escapeHTML(r.name)}">${r.why ? 'Grab anyway' : 'Grab'}</button></li>`).join('')}</ul>`;
		render($('.results', dialog), warning + body);
		dialog.shown = rows;
	}

	const onState = () => {
		if (view.blocked && !state.vpnDown) {
			search();
			input.focus();
		}
	};
	document.addEventListener('statechange', onState);
	dialog.addEventListener('close', () => document.removeEventListener('statechange', onState));

	$('form', dialog).addEventListener('submit', (e) => {
		e.preventDefault();
		search();
	});
	dialog.addEventListener('change', (e) => {
		if (!e.target.dataset.filter) return;
		view[e.target.dataset.filter] = e.target.value;
		draw();
		announce(`${plural(dialog.shown.length, 'release')} shown`);
	});
	dialog.addEventListener('click', (e) => {
		const el = e.target.closest('button');
		if (!el || el.getAttribute('aria-disabled') === 'true') return;
		if ('own' in el.dataset) {
			dialog.addEventListener('close', () => openOwnRelease(target), { once: true });
			dialog.close();
		} else if ('rejected' in el.dataset) {
			view.rejected = !view.rejected;
			draw();
			announce(`${plural(dialog.shown.length, 'release')} shown`);
		} else if ('clear' in el.dataset) {
			Object.assign(view, { quality: '', indexer: '', rejected: true });
			draw();
			$('.results', dialog).focus();
		} else if ('restore' in el.dataset) {
			input.value = original;
			input.focus();
			search();
		} else if ('retry' in el.dataset) {
			view.retrying = true;
			draw();
			setTimeout(() => {
				view.indexerDown = view.retrying = false;
				if (dialog.isConnected) draw();
				announce('Demo Index answered: no more releases');
			}, 1200);
		} else if (el.dataset.grab) {
			const release = dialog.shown[Number(el.dataset.grab)];
			dialog.close();
			startGrab(target, release);
		}
	});
	search();
	// Ready to type with a keyboard; on touch, don't bring up the on-screen one.
	if (matchMedia('(pointer: coarse)').matches) {
		const heading = $('h2', dialog);
		heading.tabIndex = -1;
		heading.focus();
	} else {
		input.focus();
	}
}

/* ---------- your own magnet link or .torrent file ---------- */

/** The release name inside a magnet link, '' if it has none, or null if it isn't a magnet link. */
function magnetName(text) {
	if (!/^magnet:\?/i.test(text) || !/[?&]xt=urn:btih:[a-z0-9]{32,40}(&|$)/i.test(text)) return null;
	return new URLSearchParams(text.slice(text.indexOf('?') + 1)).get('dn') ?? '';
}

function qualityOf(name) {
	const resolution = /(2160|1080|720|480)p/i.exec(name)?.[1];
	if (!resolution) return 'Unknown quality';
	return `${/blu-?ray/i.test(name) ? 'Bluray' : /web/i.test(name) ? 'WEBDL' : 'HDTV'}-${resolution}p`;
}

/** The title and episodes a release name seems to be for, as a target, or ''. */
function guessTarget(name) {
	const plain = (text) => text.toLowerCase().replace(/&/g, 'and').replace(/[^a-z0-9]+/g, ' ').trim();
	const text = plain(name);
	const starts = (item) => `${text} `.startsWith(`${plain(item.title)} `);
	const code = /\bs(\d+)(?:e(\d+))?/i.exec(name.replace(/[._]/g, ' '));
	if (!code) {
		const movie = state.movies.find(starts);
		return movie ? `movie:${movie.id}` : '';
	}
	const show = state.shows.find(starts);
	const [season, episode] = [Number(code[1]), Number(code[2])];
	if (!show || !seasonNumbers(show).includes(season)) return '';
	return episodeNumbers.includes(episode) ? `episode:${show.id}:${season}:${episode}` : `season:${show.id}:${season}`;
}

/** Asks for a magnet link or .torrent file, and what it is for unless fixed says so. */
function openOwnRelease(fixed = '') {
	const dialog = openDialog('Add your own release', `<form class="dialog-body" id="own" novalidate>
			<label class="field"><span>Magnet link</span><input name="magnet" autocomplete="off" placeholder="magnet:?xt=…"></label>
			<div class="field"><span>Or a .torrent file</span><div class="actions"><label class="btn file">Choose file…<input type="file" name="file" accept=".torrent" class="visually-hidden"></label><span class="small muted" data-file>No file chosen</span></div></div>
			<div data-for></div>
			<p class="error" role="alert"></p>
			<p class="small muted">Your quality limits don’t apply to releases you add yourself.</p></form>`,
		'<button class="btn primary" form="own">Download</button>', 'narrow own');
	const magnet = $('[name="magnet"]', dialog);
	const file = $('[name="file"]', dialog);
	const view = { target: fixed, touched: Boolean(fixed) };

	const releaseName = () => (file.files[0] ? file.files[0].name.replace(/\.torrent$/i, '') : magnetName(magnet.value.trim()));

	function drawFor() {
		const { kind, item, type, season, episode } = view.target ? parseTarget(view.target) : {};
		const effect = view.target ? consequences(view.target).replace('Grabbing one adds', 'This adds') : '';
		const group = (label, k, items) => `<optgroup label="${label}">${[...items].sort((a, b) => a.title.localeCompare(b.title)).map((x) => `<option value="${k}:${x.id}" ${item === x ? 'selected' : ''}>${x.title} (${x.year})</option>`).join('')}</optgroup>`;
		const picks = fixed
			? `<p><span class="muted">For</span> ${targetTitle(fixed)}</p>`
			: `<label class="field"><span>What is it?</span><select data-key="own-title" data-pick="title"><option value="">Choose a title</option>${group('Movies', 'movie', state.movies)}${group('Shows', 'show', state.shows)}</select></label>
				${kind === 'show' ? `<div class="pair"><label class="field"><span>Season</span><select data-key="own-season" data-pick="season">${seasonNumbers(item).map((n) => `<option ${n === season ? 'selected' : ''}>${n}</option>`).join('')}</select></label>
				<label class="field"><span>Episode</span><select data-key="own-episode" data-pick="episode"><option value="">Whole season</option>${episodeNumbers.map((n) => `<option ${type === 'episode' && n === episode ? 'selected' : ''}>${n}</option>`).join('')}</select></label></div>` : ''}`;
		render($('[data-for]', dialog), `${picks}${effect ? `<p class="consequences">${effect}</p>` : ''}`);
	}

	/** Fills in what the name says, until you choose for yourself. */
	function guess() {
		$('.error', dialog).textContent = '';
		magnet.removeAttribute('aria-invalid');
		if (view.touched) return;
		view.target = guessTarget(releaseName() ?? '');
		drawFor();
		if (view.target) announce(`Looks like ${targetTitle(view.target)}`);
	}
	function fail(message, field) {
		$('.error', dialog).textContent = message;
		if (field === magnet) magnet.setAttribute('aria-invalid', 'true');
		field.focus();
	}

	magnet.addEventListener('input', () => {
		file.value = '';
		$('[data-file]', dialog).textContent = 'No file chosen';
		guess();
	});
	dialog.addEventListener('change', (e) => {
		if (e.target === file) {
			magnet.value = '';
			$('[data-file]', dialog).textContent = file.files[0]?.name ?? 'No file chosen';
			return guess();
		}
		if (!e.target.dataset.pick) return;
		view.touched = true;
		const title = $('[data-pick="title"]', dialog).value;
		const [kind, id] = title.split(':');
		if (kind === 'show') {
			const changedTitle = e.target.dataset.pick === 'title';
			const season = changedTitle ? 1 : $('[data-pick="season"]', dialog).value;
			const episode = changedTitle ? '' : $('[data-pick="episode"]', dialog).value;
			view.target = episode ? `episode:${id}:${season}:${episode}` : `season:${id}:${season}`;
		} else view.target = title;
		drawFor();
	});
	$('form', dialog).addEventListener('submit', (e) => {
		e.preventDefault();
		if (!file.files[0] && !magnet.value.trim()) return fail('Paste a magnet link or choose a .torrent file.', magnet);
		if (file.files[0] && !/\.torrent$/i.test(file.files[0].name)) return fail('That isn’t a .torrent file.', file);
		const name = releaseName();
		if (name === null) return fail('That isn’t a complete magnet link. It should start with magnet:?xt=urn:btih:', magnet);
		if (!view.target) return fail('Choose which movie or show this is.', $('[data-pick="title"]', dialog));
		dialog.close();
		startGrab(view.target, { name: escapeHTML(name || 'Name not known yet'), quality: qualityOf(name), size: 6.4 });
	});
	drawFor();
	magnet.focus();
}
