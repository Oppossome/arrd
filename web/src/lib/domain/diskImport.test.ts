import { describe, expect, it } from 'vitest';
import type { DiskImportItem } from '../api/types';
import { groupFound, importRequest, searchText } from './diskImport';

const match = { tmdb_id: 900001, title: 'The Glass Orchard', year: 1999 };
const item = (id: number, over: Partial<DiskImportItem> = {}): DiskImportItem => ({ id, media_type: 'movie', path: `/m/${id}`, size: 1, ...over });
const ids = (items: { id: number }[]) => items.map((i) => i.id);

describe('groupFound', () => {
	const items = [item(1, { match }), item(2, { match, doubt: 'More than one.' }), item(3, { doubt: 'No movie has this name.' }), item(4, { match })];

	it('sorts items by what they need', () => {
		const g = groupFound(items, { 4: { leftOut: true } });
		expect([ids(g.ready), ids(g.check), ids(g.unknown), ids(g.leftOut)]).toEqual([[1], [2], [3], [4]]);
	});
	it('takes the user’s choice over any doubt', () => {
		const pick = { tmdb_id: 900002, title: 'Paper Lanterns', year: 2004 };
		const g = groupFound(items, { 2: { pick: match }, 3: { pick } });
		expect(ids(g.ready)).toEqual([1, 2, 3, 4]);
		expect(importRequest(g.ready.slice(1, 3), true)).toEqual({
			items: [
				{ id: 2, tmdb_id: 900001 },
				{ id: 3, tmdb_id: 900002 }
			],
			get_missing: true
		});
	});
});

describe('searchText', () => {
	it.each([
		['/m/The Glass Orchard (2019)', 'The Glass Orchard'],
		['/m/Paper.Lanterns.2004.1080p.BluRay.mkv', 'Paper Lanterns'],
		['/m/Lampions.mkv', 'Lampions']
	])('reads %s as %s', (path, want) => expect(searchText(path)).toBe(want));
});
