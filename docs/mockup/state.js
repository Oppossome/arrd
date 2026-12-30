// The mockup's single source of truth. Every status shown on any page comes
// from the functions here, so screens cannot disagree with each other.
//
// Changes live in sessionStorage: they carry from page to page and end with
// the tab. Add ?reset to any page to start over. states.html lists the other
// switches (?vpn=down, ?library=empty, ?files=unreadable).

const STORE_KEY = 'arrd-mockup-6';
const query = new URLSearchParams(location.search);

function initialState() {
	return {
		movies: structuredClone(MOVIES),
		shows: structuredClone(SHOWS),
		downloads: structuredClone(DOWNLOADS),
		vpnDown: false,
		noRelease: [], // targets whose last search found nothing acceptable
		waiting: [], // targets to search for once the VPN is back
		nextId: 100
	};
}

function loadState() {
	try {
		return JSON.parse(sessionStorage.getItem(STORE_KEY)) ?? initialState();
	} catch {
		return initialState(); // storage blocked: changes last until you leave the page
	}
}

let state = query.has('reset') ? initialState() : loadState();
const searching = new Set(); // targets being searched right now; not saved

if (query.get('vpn')) state.vpnDown = query.get('vpn') === 'down';
if (query.get('library') === 'empty') emptyLibrary();
if (query.get('files') === 'unreadable') for (const d of state.downloads) if (d.files) d.files = unreadableFiles();
save();
// Drop the switches from the address, so a refresh doesn't undo what you did since.
const SWITCHES = ['reset', 'vpn', 'library', 'files'];
if (SWITCHES.some((key) => query.has(key))) {
	for (const key of SWITCHES) query.delete(key);
	history.replaceState(null, '', `${location.pathname}${query.size ? `?${query}` : ''}${location.hash}`);
}

function emptyLibrary() {
	for (const t of [...state.movies, ...state.shows]) Object.assign(t, { owned: false, file: undefined, have: undefined, also: undefined });
	state.downloads = [];
}

function save() {
	try {
		sessionStorage.setItem(STORE_KEY, JSON.stringify(state));
	} catch {
		/* storage blocked; see loadState */
	}
}

/** Saves and redraws. */
function changed() {
	save();
	document.dispatchEvent(new Event('statechange'));
}

/* ---------- reading ---------- */

const find = (kind, id) => (kind === 'movie' ? state.movies : state.shows).find((x) => x.id === Number(id));
const download = (id) => state.downloads.find((d) => d.id === Number(id));

/** The one definition of an active download: anything not finished or failed. */
const isActive = (d) => ['queued', 'downloading', 'importing'].includes(d.status);
const activeDownloads = () => state.downloads.filter(isActive);
const unmatchedDownloads = () => state.downloads.filter((d) => d.status === 'unmatched');
/** Imported, but still uploading to others. */
const isSeeding = (d) => Boolean(d.seeding);
const seedingDownloads = () => state.downloads.filter(isSeeding);
const failedDownloads = () => state.downloads.filter((d) => d.status === 'failed');
const downloadsOf = (kind, item) => state.downloads.filter((d) => d.kind === kind && d.item === item.id);
const isMoving = (d) => d.status === 'downloading' && !d.paused && !state.vpnDown;
const totalSpeed = (direction) => (state.vpnDown ? 0 : state.downloads.filter((d) => (isActive(d) || isSeeding(d)) && !d.paused).reduce((sum, d) => sum + (d[direction] ?? 0), 0));

/** When something that isn't out yet will be; undefined once it is. */
const releaseDate = (kind, item, season, episode) => (kind === 'movie' ? item.out : item.airs?.[season]?.[episode]);

/** have counts a season's episodes from the first; also lists others, as '2:5'. */
const hasEpisode = (show, season, episode) => episode <= (show.have?.[season] ?? 0) || Boolean(show.also?.includes(`${season}:${episode}`));

/** Whether a show's download is expected to contain an episode. Without a list it is the whole show. */
const contains = (d, season, episode) => !d.episodes || (d.season === season && d.episodes.includes(episode));

/**
 * Status of a movie, or of one episode of a show:
 * none (not in library) | downloading | have | unmatched | failed | upcoming (not out yet)
 * | missing | unmonitored.
 * `download` is the active or failed download, if any. A file you have stays
 * "have" while its replacement downloads: nothing is lost until the import.
 */
function statusOf(kind, item, season, episode) {
	const matching = downloadsOf(kind, item).filter((d) => kind === 'movie' || contains(d, season, episode));
	const active = matching.find(isActive);
	if (kind === 'movie' ? item.file : hasEpisode(item, season, episode)) return { status: 'have', download: active };
	if (active) return { status: 'downloading', download: active };
	if (!item.owned) return { status: 'none' };
	const unmatched = !releaseDate(kind, item, season, episode) && matching.find((d) => d.status === 'unmatched');
	if (unmatched) return { status: 'unmatched', download: unmatched };
	const failed = matching.find((d) => d.status === 'failed');
	if (failed) return { status: 'failed', download: failed };
	if (releaseDate(kind, item, season, episode)) return { status: 'upcoming' };
	return { status: isWanted(item, season, episode) ? 'missing' : 'unmonitored' };
}

/**
 * Whether arrd looks for this automatically. A show is monitored as a whole,
 * except seasons in `skip`; or, when `only` is set, just the seasons ('2')
 * and episodes ('2:1') listed there.
 */
function isWanted(item, season, episode) {
	if (!item.monitored) return false;
	if (item.only) return item.only.includes(String(season)) || item.only.includes(`${season}:${episode}`);
	return !(item.skip ?? []).includes(season);
}

const episodeNumbers = Array.from({ length: EPISODES_PER_SEASON }, (_, i) => i + 1);
const seasonNumbers = (show) => Array.from({ length: show.seasons }, (_, i) => i + 1);

/**
 * How many of a title's parts (one for a movie, else episodes) are in each
 * status. Parts being replaced count as both have and downloading. `out` is how
 * many have been released: what "5 of 5" counts against.
 */
function tally(kind, item, onlySeason) {
	const counts = { total: 0, none: 0, downloading: 0, have: 0, unmatched: 0, failed: 0, missing: 0, unmonitored: 0, upcoming: 0, replacing: 0 };
	const add = (s) => {
		counts[s.status]++;
		counts.total++;
		if (s.status === 'have' && s.download) {
			counts.replacing++;
			counts.downloading++;
		}
	};
	if (kind === 'movie') add(statusOf(kind, item));
	else for (const s of onlySeason ? [onlySeason] : seasonNumbers(item)) for (const e of episodeNumbers) add(statusOf(kind, item, s, e));
	counts.out = counts.total - counts.upcoming;
	return counts;
}

/** The next episode of a show to air, if one is announced. */
function nextEpisode(show) {
	for (const season of seasonNumbers(show)) for (const episode of episodeNumbers) if (releaseDate('show', show, season, episode)) return { season, episode, date: releaseDate('show', show, season, episode) };
}

const library = () => [
	...state.movies.filter((m) => m.owned).map((item) => ({ kind: 'movie', item, counts: tally('movie', item) })),
	...state.shows.filter((s) => s.owned).map((item) => ({ kind: 'show', item, counts: tally('show', item) }))
];

/* ---------- targets: what a search or a grab is for ---------- */

// Written as text so buttons can carry them:
// movie:ID, show:ID, season:ID:N, episode:ID:N:E, collection:MOVIE_ID
function parseTarget(text) {
	const [type, id, season, episode] = text.split(':');
	const kind = type === 'movie' || type === 'collection' ? 'movie' : 'show';
	return { type, kind, item: find(kind, id), season: Number(season) || undefined, episode: Number(episode) || undefined };
}

const pad = (n) => String(n).padStart(2, '0');
const episodeCode = (season, episodes) => {
	if (episodes.length === EPISODES_PER_SEASON) return `S${pad(season)}`;
	const last = episodes.at(-1);
	return `S${pad(season)}E${pad(episodes[0])}${episodes.length > 1 ? `-E${pad(last)}` : ''}`;
};

function targetTitle(text) {
	const { type, item, season, episode } = parseTarget(text);
	if (type === 'collection') return item.collection;
	if (type === 'season') return `${item.title} · Season ${season}`;
	if (type === 'episode') return `${item.title} · ${episodeCode(season, [episode])}`;
	return item.title;
}

/** The search text arrd would send to indexers. */
function targetQuery(text) {
	const { type, item, season, episode } = parseTarget(text);
	const base = item.title.replace('&', 'and').replace(/[^\w\s-]/g, '');
	if (type === 'collection') return item.collection;
	if (type === 'season') return `${base} S${pad(season)}`;
	if (type === 'episode') return `${base} ${episodeCode(season, [episode])}`;
	return `${base} ${item.year}`;
}

const missingEpisodes = (show, season) => episodeNumbers.filter((e) => !releaseDate('show', show, season, e) && ['missing', 'failed', 'unmonitored', 'none'].includes(statusOf('show', show, season, e).status));

/* ---------- changing ---------- */

const overlaps = (d, kind, item, season, episodes) =>
	d.kind === kind && d.item === item.id && (kind === 'movie' || episodes.some((e) => contains(d, season, e)));

/** Starts a download, replacing any unfinished one for the same thing. */
function addDownload({ kind, item, season, episodes, release, quality, size }) {
	state.downloads = state.downloads.filter((d) => d.status === 'imported' || !overlaps(d, kind, item, season, episodes));
	if (!item.owned) Object.assign(item, { owned: true, monitored: true, have: kind === 'show' ? {} : undefined });
	const d = { id: state.nextId++, kind, item: item.id, season, episodes, release, quality, size, status: 'queued', percent: 0, down: 4.8, up: 0, eta: '18 min', peers: 23 };
	state.downloads.unshift(d);
	setTimeout(() => {
		startQueued();
		changed();
	}, 2000);
	return d;
}

function startQueued() {
	if (state.vpnDown) return;
	for (const d of state.downloads) if (d.status === 'queued') Object.assign(d, { status: 'downloading', percent: 1 });
}
startQueued(); // whatever was queued on the previous page has started by now

/** What a hand-picked release for this target contains. */
const targetEpisodes = ({ type, item, season, episode }) => (type === 'season' ? episodeNumbers.filter((e) => !releaseDate('show', item, season, e)) : type === 'episode' ? [episode] : undefined);

/**
 * Grabs one release chosen by hand. For a show you don't have yet, only what
 * you picked is monitored; arrd doesn't go on to fetch the rest.
 */
function grab(targetText, release) {
	const target = parseTarget(targetText);
	const { type, kind, item, season, episode } = target;
	const episodes = targetEpisodes(target);
	if (!item.owned && kind === 'show') item.only = [type === 'season' ? String(season) : `${season}:${episode}`];
	state.noRelease = state.noRelease.filter((t) => t !== targetText);
	return addDownload({ kind, item, season, episodes, release: release.name, quality: release.quality, size: release.size });
}

/** Whether a search for target a already includes everything target b asks for. */
function covers(a, b) {
	if (a === b) return true;
	const [x, y] = [parseTarget(a), parseTarget(b)];
	if (x.kind !== 'show' || y.kind !== 'show' || x.item !== y.item) return false;
	if (x.type === 'season') return y.type === 'episode' && x.season === y.season;
	if (x.type !== 'show') return false;
	// A search for a whole show leaves out what isn't monitored.
	return (y.episode ? [y.episode] : missingEpisodes(y.item, y.season)).every((e) => ['missing', 'failed'].includes(statusOf('show', y.item, y.season, e).status));
}

/** 'searching' or 'waiting' (for the VPN) if a request already covers this target, else ''. */
function pending(target) {
	if ([...searching].some((t) => covers(t, target))) return 'searching';
	return state.waiting.some((t) => covers(t, target)) ? 'waiting' : '';
}

/** Splits episode numbers into unbroken runs: 1, 2, 4 becomes [1, 2] and [4]. */
function runs(numbers) {
	const result = [];
	for (const n of numbers) {
		if (result.at(-1)?.at(-1) === n - 1) result.at(-1).push(n);
		else result.push([n]);
	}
	return result;
}

/**
 * Searches for what each target is missing and grabs the best release. Nothing
 * is searched while the VPN is down: targets wait, and reconnect() runs them.
 * A wider request absorbs narrower ones, and nothing under way is replaced.
 */
function getBest(requested, done) {
	const targets = requested.filter((t) => !pending(t));
	if (!targets.length) return;
	const absorbed = (t) => targets.some((wider) => covers(wider, t));
	state.waiting = state.waiting.filter((t) => !absorbed(t));
	for (const t of [...searching]) if (absorbed(t)) searching.delete(t);
	if (state.vpnDown) {
		state.waiting = [...new Set([...state.waiting, ...targets])];
		changed();
		return done([], [], targets);
	}
	for (const t of targets) searching.add(t);
	changed();
	setTimeout(() => {
		const started = [];
		const nothing = [];
		for (const text of targets) {
			if (!searching.delete(text)) continue; // absorbed by a wider request
			const { type, kind, item, season, episode } = parseTarget(text);
			const base = targetQuery(type === 'show' ? `movie:${item.id}` : text);
			if (!item.owned) continue; // removed while searching
			if (item.onlyRejected) {
				nothing.push(item);
				if (!state.noRelease.includes(text)) state.noRelease.push(text);
			} else if (kind === 'movie') {
				if (!['have', 'downloading', 'upcoming'].includes(statusOf(kind, item).status)) started.push(addDownload({ kind, item, release: `${base.replaceAll(' ', '.')}.1080p.BluRay.x264-QUILL`, quality: 'Bluray-1080p', size: 10.2 }));
			} else {
				const name = item.title.replace('&', 'and').replace(/[^\w\s-]/g, '').replaceAll(' ', '.');
				for (const s of season ? [season] : seasonNumbers(item)) {
					const wanted = type === 'show' ? episodeNumbers.filter((e) => ['missing', 'failed'].includes(statusOf('show', item, s, e).status)) : missingEpisodes(item, s);
					for (const episodes of runs(episode ? wanted.filter((e) => e === episode) : wanted)) started.push(addDownload({ kind, item, season: s, episodes, release: `${name}.${episodeCode(s, episodes)}.1080p.WEB-DL.H264-MOSS`, quality: 'WEBDL-1080p', size: Number((episodes.length * 1.9).toFixed(1)) }));
				}
			}
		}
		changed();
		done(started, nothing, []);
	}, 1400);
}

function cancelWaiting(targets) {
	state.waiting = state.waiting.filter((t) => !targets.includes(t));
	changed();
}

function togglePause(ids) {
	const list = ids.map(download).filter((d) => d.status !== 'importing');
	const pause = list.some((d) => !d.paused);
	for (const d of list) d.paused = pause;
	changed();
	return pause;
}

function removeDownload(id) {
	state.downloads = state.downloads.filter((d) => d.id !== Number(id));
	changed();
}

function removeTitle(kind, item) {
	state.downloads = state.downloads.filter((d) => !(d.kind === kind && d.item === item.id));
	Object.assign(item, { owned: false, monitored: false, file: undefined, have: undefined, also: undefined, skip: undefined, only: undefined });
	state.waiting = state.waiting.filter((t) => parseTarget(t).item !== item);
	changed();
}

/**
 * Sets what a file is. Files that arrd is unsure of follow it, by the numbers
 * in their names, so one pick can settle a whole batch. Files after it follow
 * up to your next pick; files before it only if they had no match. What you
 * picked yourself, or arrd recognized by name, stays. Returns how many moved.
 */
function pickFile(d, index, pick) {
	const file = d.files[index];
	Object.assign(file, { pick, by: pick ? 'you' : undefined });
	const show = find('show', d.item);
	const episodes = seasonNumbers(show).flatMap((s) => episodeNumbers.filter((e) => !releaseDate('show', show, s, e)).map((e) => `${s}:${e}`));
	const start = episodes.indexOf(pick);
	if (start < 0 || !file.n) return 0;
	const nextPick = Math.min(...d.files.filter((f) => f.by === 'you' && f.n > file.n).map((f) => f.n));
	let moved = 0;
	for (const f of d.files) {
		if (!f.n || f === file || ['you', 'name'].includes(f.by) || (f.n < file.n ? f.pick : f.n >= nextPick)) continue;
		const next = episodes[start + f.n - file.n] ?? '';
		if (next !== f.pick) moved++;
		Object.assign(f, { pick: next, by: next ? 'number' : undefined, why: next ? `Counted from file ${file.n}` : 'Its number is outside the show’s episodes' });
	}
	return moved;
}

/** Imports an unmatched download as the episodes ('season:episode') you gave its files. */
function importMatched(d, picks) {
	const show = find('show', d.item);
	show.also = [...new Set([...(show.also ?? []), ...picks])];
	Object.assign(d, { status: 'imported', when: 'Just now', files: undefined, seeding: { uploaded: 0, time: 'less than an hour' } });
	state.downloads = [d, ...state.downloads.filter((x) => x !== d)]; // newest first
	changed();
}

/* ---------- importing existing files ---------- */

const hasFiles = (kind, item) => (kind === 'movie' ? Boolean(item.file) : Object.values(item.have ?? {}).some((n) => n > 0));

/** Everything in the folders, sorted into what is new and what the library already has. */
function scanFolders(folder = '') {
	const root = (kind) => FOLDERS[kind][0].path;
	const known = [
		...MOVIES.filter((m) => m.file).map((m) => ({ kind: 'movie', path: `${root('movie')}/${m.title} (${m.year})`, item: m.id, file: m.file })),
		...SHOWS.filter((s) => hasFiles('show', s)).map((s) => ({ kind: 'show', path: `${root('show')}/${s.title} (${s.year})`, item: s.id, have: s.have }))
	];
	const all = [...known, ...SCAN].filter((entry) => !folder || entry.path.startsWith(`${folder}/`));
	const imported = (entry) => {
		const list = entry.kind === 'movie' ? state.movies : state.shows;
		return list.some((x) => hasFiles(entry.kind, x) && (x.path === entry.path || (!entry.why && x.id === entry.item)));
	};
	return { found: all.filter((entry) => !imported(entry)), already: all.filter(imported) };
}

/**
 * Records files where they are. entries: [{ kind, path, item, file, have }].
 * Unless getMissing is set, a show's gaps are left alone and only new
 * episodes are monitored, so importing never starts a pile of downloads.
 */
function importEntries(entries, getMissing) {
	for (const { kind, path, item: id, file, have } of entries) {
		const item = find(kind, id);
		const isNew = !item.owned;
		Object.assign(item, { owned: true, path }, kind === 'movie' ? { file } : { have });
		if (isNew) Object.assign(item, { monitored: true, only: undefined, skip: kind === 'show' && !getMissing ? seasonNumbers(item) : [] });
	}
	changed();
}
