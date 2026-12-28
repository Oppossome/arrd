// Titles found on disk, sorted by what they need from the user before they
// can be imported.

import type { DiskImportItem, DiskImportMatch, DiskImportRequest } from '../api/types';

/** What the user said about an item, by item id. */
export type Decisions = Record<number, { pick?: DiskImportMatch; leftOut?: boolean } | undefined>;

export interface FoundItem extends DiskImportItem {
	/** The user chose match, which settles any doubt. */
	picked: boolean;
}

export interface FoundGroups {
	/** arrd has a guess but isn't sure. */
	check: FoundItem[];
	unknown: FoundItem[];
	ready: FoundItem[];
	leftOut: FoundItem[];
}

export function groupFound(items: DiskImportItem[], decisions: Decisions): FoundGroups {
	const groups: FoundGroups = { check: [], unknown: [], ready: [], leftOut: [] };
	for (const item of items) {
		const said = decisions[item.id];
		const found: FoundItem = { ...item, match: said?.pick ?? item.match, picked: !!said?.pick };
		if (said?.leftOut) groups.leftOut.push(found);
		else if (!found.match) groups.unknown.push(found);
		else if (item.doubt && !found.picked) groups.check.push(found);
		else groups.ready.push(found);
	}
	return groups;
}

export const importRequest = (ready: FoundItem[], getMissing: boolean): DiskImportRequest => ({
	items: ready.flatMap((i) => (i.match ? [{ id: i.id, tmdb_id: i.match.tmdb_id }] : [])),
	get_missing: getMissing
});

export const matchName = (m: DiskImportMatch) => (m.year ? `${m.title} (${m.year})` : m.title);

/** The last part of a path. */
export const fileName = (path: string) => path.split('/').at(-1) ?? path;

/** What to search TMDB for at first: the name on disk, without a year that may be wrong or an extension. */
export const searchText = (path: string) =>
	fileName(path)
		.replace(/\.[a-z0-9]{2,4}$/i, '')
		.replace(/[ .(]+(19|20)\d\d\b.*$/, '')
		.replace(/[._]+/g, ' ')
		.trim();

export const plural = (n: number, noun: string) => `${n} ${noun}${n === 1 ? '' : 's'}`;
