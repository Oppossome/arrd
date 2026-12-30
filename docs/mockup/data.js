// Fictional sample data shared by every mockup page.
// This is the starting point; state.js copies it and applies what you do.
//
// art: [motif, sky, middle, foreground] – see artwork() in mockup.js.
// owned: in the library. file: a movie's file. have: a show's episodes on
// disk, per season. Every season has eight episodes. What a title's status is
// (missing, downloading, failed…) is never stored: state.js works it out.
// out: when an unreleased movie comes out digitally. airs: dates of episodes
// that haven't aired, by season and episode.

const EPISODES_PER_SEASON = 8;

const MOVIES = [
	{ id: 1, title: 'The Glass Orchard', year: 1999, owned: true, monitored: true, file: { quality: 'Bluray-1080p', size: 11.4 }, runtime: '2h 4m', rating: 8.1, cert: 'PG-13', lang: 'English', genres: ['Drama', 'Mystery'], collection: 'The Orchard Collection', art: ['trees', '#e9b872', '#90643a', '#26352c'], overview: 'A glassblower inherits an orchard where nothing has grown for thirty years, and a ledger listing every visitor who never left.' },
	{ id: 2, title: 'Station 2087', year: 2021, owned: true, monitored: true, runtime: '1h 52m', rating: 7.4, cert: 'R', lang: 'English', genres: ['Science Fiction', 'Thriller'], art: ['orbit', '#101b3d', '#3e5ba9', '#f2a65a'], overview: 'The last maintenance crew on a decommissioned station receives a docking request from a ship they watched burn.' },
	{ id: 3, title: 'Moth-Girl Never Again', year: 2018, owned: true, monitored: true, onlyRejected: true, runtime: '1h 38m', rating: 6.9, cert: 'PG-13', lang: 'Japanese', genres: ['Fantasy', 'Comedy'], art: ['rays', '#3b1f4a', '#a8437a', '#ffd9a0'], overview: 'A retired teenage superhero is dragged back for one more summer by the only villain who remembers her name.' },
	{ id: 4, title: 'Lanterns at Low Tide', year: 2023, owned: true, monitored: true, file: { quality: 'WEBDL-1080p', size: 8.9 }, runtime: '2h 11m', rating: 8.4, cert: 'PG', lang: 'French', genres: ['Drama', 'Romance'], art: ['waves', '#18344a', '#3f7c85', '#f6c667'], overview: 'Once a year the bay empties and the village walks out to light the wrecks. This year, one of them is already lit.' },
	{ id: 5, title: 'Paper Cartographers', year: 2016, owned: true, monitored: true, file: { quality: 'Bluray-1080p', size: 9.8 }, runtime: '1h 47m', rating: 7.7, cert: 'PG', lang: 'English', genres: ['Adventure', 'Family'], art: ['hills', '#f3dfc1', '#cc7a4b', '#4a3b52'], overview: 'Two sisters discover that the maps they draw in their attic are quietly becoming accurate.' },
	{ id: 6, title: 'The Ninth Ferryman', year: 2024, owned: true, monitored: true, runtime: '2h 19m', rating: 7.9, cert: 'R', lang: 'English', genres: ['Fantasy', 'Drama'], art: ['waves', '#2a1a1f', '#7b2d35', '#e8d5b0'], overview: 'Eight ferrymen refused the passenger. The ninth needs the money.' },
	{ id: 7, title: 'Copper Weather', year: 2011, owned: true, monitored: true, file: { quality: 'WEBDL-1080p', size: 6.2 }, runtime: '1h 41m', rating: 7.0, cert: 'PG-13', lang: 'English', genres: ['Western', 'Drama'], art: ['hills', '#e2703a', '#9c3d27', '#2f1b1a'], overview: 'A telegraph operator in a dying mining town starts receiving forecasts for storms that have not formed yet.' },
	{ id: 8, title: 'Quiet Engines', year: 2020, owned: true, monitored: false, runtime: '1h 33m', rating: 6.4, cert: 'PG-13', lang: 'German', genres: ['Thriller'], art: ['towers', '#1d2b34', '#4b6b73', '#d8e06b'], overview: 'A noise inspector is hired to certify a factory that makes no sound at all.' },
	{ id: 9, title: 'A Winter for Magpies', year: 2014, owned: true, monitored: true, file: { quality: 'Bluray-1080p', size: 10.6 }, runtime: '1h 58m', rating: 7.8, cert: 'PG', lang: 'English', genres: ['Mystery', 'Drama'], art: ['trees', '#cfdde6', '#7f9bad', '#1f2a36'], overview: 'Small bright things keep vanishing from a snowed-in hotel, and every guest has a reason to be glad.' },
	{ id: 10, title: 'Night Shift at the Observatory', year: 2022, owned: true, monitored: true, runtime: '1h 29m', rating: 7.3, cert: 'PG', lang: 'English', genres: ['Comedy', 'Science Fiction'], art: ['orbit', '#251a3f', '#6a4fa3', '#9fe0d0'], overview: 'The new night guard is told to ignore the telescope if it waves.' },
	{ id: 11, title: 'Halfway to Verrin', year: 2025, runtime: '2h 6m', rating: 7.6, cert: 'PG-13', lang: 'English', genres: ['Adventure', 'Science Fiction'], art: ['hills', '#0f3b3f', '#2f8f83', '#f4e3b2'], overview: 'A courier takes the long road across a planet that rearranges itself every night.' },
	{ id: 12, title: 'The Understudy’s Ghost', year: 2025, runtime: '1h 44m', rating: 7.1, cert: 'PG-13', lang: 'French', genres: ['Comedy', 'Mystery'], art: ['rays', '#4a0f1f', '#b3263e', '#f7d488'], overview: 'She finally got the lead. Unfortunately, so did the previous actress.' },
	{ id: 13, title: 'Tin Harbour', year: 2025, runtime: '1h 55m', rating: 6.8, cert: 'R', lang: 'German', genres: ['Crime', 'Drama'], art: ['towers', '#3a4552', '#738290', '#f08a4b'], overview: 'A customs clerk notices one container that has been arriving, unopened, for eleven years.' },
	{ id: 14, title: 'Saltglass', year: 2024, runtime: '2h 1m', rating: 8.0, cert: 'PG-13', lang: 'English', genres: ['Fantasy', 'Romance'], art: ['waves', '#5d2a5c', '#c95d8b', '#ffe0b5'], overview: 'A windowmaker falls for the reflection that is always a few seconds late.' },
	{ id: 15, title: 'Orbit of Small Things', year: 2025, runtime: '1h 36m', rating: 7.5, cert: 'PG', lang: 'Japanese', genres: ['Family', 'Science Fiction'], art: ['orbit', '#f4efe2', '#e07a5f', '#3d405b'], overview: 'Everything Pim loses ends up circling the same lamppost.' },
	{ id: 16, title: 'Ember Protocol Nine', year: 2025, runtime: '2h 14m', rating: 6.6, cert: 'R', lang: 'English', genres: ['Action', 'Thriller'], art: ['rays', '#120c0c', '#c1440e', '#ffb347'], overview: 'Protocols one through eight have already failed.' },
	{ id: 17, title: 'The Rainkeeper', year: 2027, owned: true, monitored: true, out: '14 March', runtime: '2h 3m', rating: 0, cert: 'PG-13', lang: 'English', genres: ['Fantasy', 'Drama'], art: ['waves', '#1c2f3a', '#3c6e80', '#cfe8dc'], overview: 'One woman in the valley decides when it rains. This spring she has stopped answering the door.' },
	{ id: 18, title: 'Nine Doors to Morrow', year: 2027, out: '2 May', runtime: '1h 49m', rating: 0, cert: 'PG', lang: 'English', genres: ['Adventure', 'Family'], art: ['towers', '#4b2f1c', '#a8693a', '#ffe2a8'], overview: 'Every door in the old hotel opens on tomorrow, except the one that opens on the day after.' }
];

const SHOWS = [
	{ id: 1, title: 'The Tidewardens', year: 2021, owned: true, monitored: true, seasons: 3, have: { 1: 8, 2: 8, 3: 5 }, runtime: '52m', rating: 8.6, cert: 'TV-14', network: 'Northlight', lang: 'English', genres: ['Drama', 'Fantasy'], art: ['waves', '#0d2538', '#1f6f8b', '#f2d6a2'], overview: 'Seven families keep the sea wall. When the tide stops going out, each of them has something to confess.' },
	{ id: 2, title: 'Marrow Lane', year: 2019, owned: true, monitored: true, seasons: 4, have: { 1: 8, 2: 8, 3: 8, 4: 8 }, runtime: '45m', rating: 8.0, cert: 'TV-MA', network: 'Channel Eleven', lang: 'English', genres: ['Crime', 'Mystery'], art: ['towers', '#2b2233', '#6d4c5b', '#f1c27d'], overview: 'A street of nine houses, four detectives and one very old argument.' },
	{ id: 3, title: 'Low Orbit Kitchen', year: 2023, owned: true, monitored: true, seasons: 2, have: { 1: 8, 2: 5 }, runtime: '28m', rating: 7.7, cert: 'TV-PG', network: 'Parallax', lang: 'English', genres: ['Comedy', 'Science Fiction'], art: ['orbit', '#f7c59f', '#ef6f6c', '#2e294e'], overview: 'Running a restaurant is hard. Running one in microgravity means the soup has opinions.' },
	{ id: 4, title: 'Signal Hollow', year: 2017, owned: true, monitored: true, seasons: 3, have: { 1: 8, 2: 8, 3: 8 }, runtime: '50m', rating: 7.9, cert: 'TV-14', network: 'Northlight', lang: 'English', genres: ['Mystery', 'Thriller'], art: ['trees', '#10231c', '#2f5d43', '#d9e76c'], overview: 'The town radio station has been off the air since 1983. People still call in.' },
	{ id: 5, title: 'Kestrel & Vane', year: 2022, owned: true, monitored: true, seasons: 2, have: { 1: 5, 2: 0 }, runtime: '58m', rating: 7.4, cert: 'TV-14', network: 'Parallax', lang: 'English', genres: ['Adventure', 'Drama'], art: ['hills', '#8fc1d4', '#48789a', '#1f2d3d'], overview: 'A falconer and a disgraced weather scientist chase a storm nobody else can see.' },
	{ id: 6, title: 'Brackwater', year: 2025, seasons: 1, runtime: '54m', rating: 8.2, cert: 'TV-MA', network: 'Northlight', lang: 'German', genres: ['Crime', 'Drama'], art: ['waves', '#23291f', '#5d6b41', '#e3c770'], overview: 'The marsh gives things back, but never to the person who lost them.' },
	{ id: 7, title: 'The Cartwright Frequency', year: 2024, seasons: 2, runtime: '42m', rating: 7.2, cert: 'TV-PG', network: 'Channel Eleven', lang: 'English', genres: ['Science Fiction', 'Family'], art: ['rays', '#1b2a49', '#4568a5', '#ffd166'], overview: 'Three siblings tune an old radio to next Tuesday.' },
	{ id: 8, title: 'Ninefold', year: 2025, seasons: 1, runtime: '48m', rating: 7.8, cert: 'TV-14', network: 'Parallax', lang: 'French', genres: ['Thriller'], art: ['towers', '#14121f', '#54428e', '#ff8fa3'], overview: 'Nine strangers share one apartment, one key and one missing hour.' },
	{ id: 9, title: 'Thistle & Thorn', year: 2025, owned: true, monitored: true, seasons: 2, have: { 1: 8, 2: 5 }, airs: { 2: { 6: '3 January', 7: '10 January', 8: '17 January' } }, runtime: '47m', rating: 8.1, cert: 'TV-14', network: 'Northlight', lang: 'English', genres: ['Mystery', 'Drama'], art: ['trees', '#2c2140', '#6d4a7d', '#e6c0d6'], overview: 'Two rival herbalists share a wall, a well and a body neither of them put there.' },
	{ id: 10, title: 'Cinder Street Choir', year: 2020, owned: true, monitored: true, seasons: 7, have: {}, airs: { 7: { 3: '3 January', 4: '10 January', 5: '17 January', 6: '24 January', 7: '31 January', 8: '7 February' } }, runtime: '24m', rating: 7.6, cert: 'TV-PG', network: 'Parallax', lang: 'Japanese', genres: ['Comedy', 'Music'], art: ['towers', '#3b1d22', '#a14b3b', '#f6d9a8'], overview: 'The worst choir in the city is also the only one the ghosts will listen to.' }
];

const EPISODES = [
	['Slack Water', 'The wall holds through the night, but the harbour bell rings with nobody near it.'],
	['What the Gulls Know', 'Imre finds a second ledger. Two families stop speaking.'],
	['The Long Ebb', 'A search party walks further out than anyone has in a century.'],
	['Oilskin', 'A coat washes up in good condition, with a return ticket in its pocket.'],
	['Soundings', 'The council votes to open the lower gates. Not everyone waits for the count.'],
	['A Lamp for Every Window', 'Power fails along the front and the old signals come back into use.'],
	['Neap', 'With the water still, there is finally time to ask who built the wall.'],
	['Landfall', 'The tide turns.']
];

// status: queued | downloading | importing | imported | failed | unmatched
// unmatched: finished, but arrd can't tell which episodes the files are.
// files: what is in it, in name order.
//   n: the number in the file's name, if any
//   pick: 'season:episode', 'none' (not an episode) or '' (not matched)
//   by: who picked it: 'name' (number and name agree), 'number' or 'you'
//   why: explains the pick, or why there is none. suggest: a likely pick.
// seeding: an imported download that still uploads: GB uploaded so far and for how
//   long. Without it, seeding has ended.
// episodes: what a show's download contains; left out for a batch of the whole
// show. Sizes in GB, speeds in MB/s.

/** A batch numbered 01 to 50 through all seasons, with a few things to sort out. */
function choirFiles() {
	const file = (label, rest) => ({ name: `[PIKA] Cinder Street Choir ${label} [1080p].mkv`, size: 0.7, ...rest });
	const files = Array.from({ length: 50 }, (_, i) => {
		const n = i + 1;
		const pick = `${Math.floor(i / EPISODES_PER_SEASON) + 1}:${(i % EPISODES_PER_SEASON) + 1}`;
		const label = `${String(n).padStart(2, '0')} - ${EPISODES[i % EPISODES_PER_SEASON][0]}`;
		return file(label, { n, pick, by: 'name', why: 'Number and episode name agree' });
	});
	files[11] = file('12 - Raincoat', { n: 12, pick: '', suggest: '2:4', why: 'Its number fits S02E04, but that episode is called Oilskin' });
	files.splice(36, 1);
	files.push(file('Extra Long Special', { pick: '', suggest: '5:5', why: 'No number in its name. The batch skips 37, which would be S05E05' }));
	files.push(file('NCOP', { size: 0.1, pick: 'none', why: 'Looks like an opening' }));
	return files;
}
/** The same batch with nothing to go on: no episode names, and numbers no season has. */
const unreadableFiles = () => Array.from({ length: 50 }, (_, i) => ({ name: `[PIKA] Cinder Street Choir ${201 + i} [1080p].mkv`, size: 0.7, n: 201 + i, pick: '', why: 'The show has no episode with this number' }));

const DOWNLOADS = [
	{ id: 1, kind: 'movie', item: 2, release: 'Station.2087.2021.1080p.BluRay.x264-QUILL', quality: 'Bluray-1080p', status: 'downloading', percent: 64, size: 11.4, down: 18.2, up: 1.1, eta: '4 min', peers: 42 },
	{ id: 2, kind: 'show', item: 1, season: 3, episodes: [6, 7, 8], release: 'The.Tidewardens.S03E06-E08.1080p.WEB-DL.H264-MOSS', quality: 'WEBDL-1080p', status: 'downloading', percent: 38, size: 7.6, down: 6.4, up: 0.3, eta: '12 min', peers: 17 },
	{ id: 3, kind: 'show', item: 3, season: 2, episodes: [6], release: 'Low.Orbit.Kitchen.S02E06.1080p.WEB-DL.H264-FERN', quality: 'WEBDL-1080p', status: 'downloading', paused: true, percent: 12, size: 1.2, down: 2.1, up: 0, eta: '9 min', peers: 6 },
	{ id: 4, kind: 'movie', item: 10, release: 'Night.Shift.at.the.Observatory.2022.1080p.WEB-DL.H264-MOSS', quality: 'WEBDL-1080p', status: 'importing', percent: 100, size: 5.7, down: 0, up: 0.4, peers: 11 },
	{ id: 5, kind: 'movie', item: 6, release: 'The.Ninth.Ferryman.2024.1080p.WEB-DL.H264-PIKA', quality: 'WEBDL-1080p', status: 'failed', size: 7.2, error: 'No video file found in the finished download.', when: 'Yesterday' },
	{ id: 6, kind: 'movie', item: 4, release: 'Lanterns.at.Low.Tide.2023.1080p.WEB-DL.H264-LuMEN', quality: 'WEBDL-1080p', status: 'imported', size: 8.9, when: 'Yesterday', up: 0.9, peers: 5, seeding: { uploaded: 5.3, time: '1 day' } },
	{ id: 7, kind: 'show', item: 2, season: 4, episodes: [1, 2, 3, 4, 5, 6, 7, 8], release: 'Marrow.Lane.S04.1080p.BluRay.x264-QUILL', quality: 'Bluray-1080p', status: 'imported', size: 34.1, when: '3 days ago', up: 1.6, peers: 12, seeding: { uploaded: 61.4, time: '3 days' } },
	{ id: 8, kind: 'movie', item: 7, release: 'Copper.Weather.2011.1080p.WEB-DL.H264-FERN', quality: 'WEBDL-1080p', status: 'imported', size: 6.2, when: '5 days ago', up: 0, peers: 0, seeding: { uploaded: 2.1, time: '5 days' } },
	{ id: 9, kind: 'show', item: 5, season: 1, episodes: [1, 2, 3, 4, 5], release: 'Kestrel.and.Vane.S01E01-E05.1080p.WEB-DL.H264-MOSS', quality: 'WEBDL-1080p', status: 'imported', size: 12.8, when: '6 days ago' },
	{ id: 10, kind: 'movie', item: 9, release: 'A.Winter.for.Magpies.2014.1080p.BluRay.x264-QUILL', quality: 'Bluray-1080p', status: 'imported', size: 10.6, when: '9 days ago' },
	{ id: 11, kind: 'show', item: 10, release: '[PIKA] Cinder Street Choir [1080p WEB-DL x264 Dual-Audio]', quality: 'WEBDL-1080p', status: 'unmatched', size: 35.1, when: 'Today', files: choirFiles() }
];

const FOLDERS = {
	movie: [{ path: '/media/movies', free: '2.1 TB free' }, { path: '/media/archive/movies', free: '640 GB free' }],
	show: [{ path: '/media/shows', free: '2.1 TB free' }]
};

// What a scan of the folders finds besides the files of titles above.
// item: the best match, if any. why: what makes it uncertain.
const SCAN = [
	{ kind: 'movie', path: '/media/movies/Halfway to Verrin (2025)', item: 11, file: { quality: 'WEBDL-1080p', size: 7.4 } },
	{ kind: 'movie', path: '/media/movies/Moth-Girl Never Again (2018)', item: 3, file: { quality: 'DVD-480p', size: 1.3 } },
	{ kind: 'show', path: '/media/shows/The Cartwright Frequency', item: 7, have: { 1: 8, 2: 3 } },
	{ kind: 'movie', path: '/media/movies/Saltglass', item: 14, file: { quality: 'Bluray-1080p', size: 9.9 }, why: 'The folder name has no year, and more than one movie has this title.' },
	{ kind: 'movie', path: '/media/movies/Tin Harbour (2019)', item: 13, file: { quality: 'WEBDL-720p', size: 3.1 }, why: 'The folder says 2019, but this movie is from 2025.' },
	{ kind: 'movie', path: '/media/movies/disc_0417.mkv', file: { quality: 'Unknown quality', size: 4.4 }, why: 'Nothing in the file name looks like a title.' },
	{ kind: 'show', path: '/media/shows/Family holidays', have: { 1: 6 }, why: 'No show has this name.' }
];
