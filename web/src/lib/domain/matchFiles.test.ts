import { describe, expect, it } from 'vitest';
import type { Episode } from '../api/types';
import { importRequest, pathInDownload, pickFile, pickOf, sortFiles, type MatchFile } from './matchFiles';

// Two seasons of three, and a special. Ids are the season and episode.
const episodes: Episode[] = [
	[2, 1], [2, 2], [2, 3], [1, 1], [1, 2], [1, 3], [0, 1]
].map(([season, episode]) => ({ id: season * 100 + episode, season, episode, title: `Part ${episode}`, monitored: true }) as Episode);
const context = { episodes, replacesFiles: false };

const file = (over: Partial<MatchFile> & { path: string }): MatchFile => ({ size: 1, episodeIds: [], leftOut: false, reason: '', ...over });
const numbered = (...numbers: number[]) => numbers.map((n) => file({ path: `b/${n}.mkv`, number: n }));
const ids = (files: MatchFile[]) => files.map((f) => f.episodeIds[0]);

describe('pickFile', () => {
	it('counts the other files from the picked one, across seasons', () => {
		const { files, moved } = pickFile(numbered(1, 2, 3, 4, 5), 'b/1.mkv', 102, context);
		expect(ids(files)).toEqual([102, 103, 201, 202, 203]);
		expect(moved).toBe(4);
		expect(files[3].reason).toBe('Counted from file 1');
	});

	it('leaves files outside the show open', () => {
		const { files } = pickFile(numbered(1, 2, 3), 'b/1.mkv', 203, context);
		expect(ids(files)).toEqual([203, undefined, undefined]);
		expect(sortFiles(files).check).toHaveLength(2);
	});

	it('fills in earlier files only if they have no match', () => {
		const start = numbered(1, 2, 3);
		start[0] = { ...start[0], episodeIds: [101], by: 'number' };
		expect(ids(pickFile(start, 'b/3.mkv', 201, context).files)).toEqual([101, 103, 201]);
	});

	it('stops at the next file the user picked', () => {
		const first = pickFile(numbered(1, 2, 3, 4), 'b/3.mkv', 201, context).files;
		const { files, moved } = pickFile(first, 'b/1.mkv', 101, context);
		expect(ids(files)).toEqual([101, 102, 201, 202]);
		expect(moved).toBe(1);
	});

	it('stops where a file known by its title breaks the count, not where one agrees', () => {
		const start = numbered(1, 2, 3, 4);
		start[1] = { ...start[1], episodeIds: [102], by: 'title' };
		expect(ids(pickFile(start, 'b/1.mkv', 101, context).files)).toEqual([101, 102, 103, 201]);
		start[2] = { ...start[2], episodeIds: [103], by: 'number' };
		expect(ids(pickFile(start, 'b/1.mkv', 103, context).files)).toEqual([103, 102, 103, undefined]);
	});

	it('moves nothing for a special, a file without a number, or no episode', () => {
		for (const pick of [1, 'none', ''] as const) expect(pickFile(numbered(1, 2), 'b/1.mkv', pick, context).moved).toBe(0);
		const { files, moved } = pickFile([file({ path: 'b/x.mkv' }), ...numbered(2)], 'b/x.mkv', 101, context);
		expect([ids(files), moved]).toEqual([[101, undefined], 0]);
	});

	it('does not replace a file the user has without being asked', () => {
		const have = { ...context, episodes: episodes.map((e) => (e.id === 102 ? { ...e, file_path: '/tv/2.mkv' } : e)) };
		const { files } = pickFile(numbered(1, 2, 3), 'b/1.mkv', 101, have);
		expect(files[1]).toMatchObject({ leftOut: true, episodeIds: [], suggestedId: 102, reason: 'You already have S01E02' });
		expect(ids(pickFile(numbered(1, 2, 3), 'b/1.mkv', 101, { ...have, replacesFiles: true }).files)).toEqual([101, 102, 103]);
	});
});

describe('sortFiles', () => {
	it('asks about open files and files that share an episode', () => {
		const files = [
			file({ path: 'b/1', episodeIds: [101] }),
			file({ path: 'b/2', episodeIds: [102] }),
			file({ path: 'b/3', episodeIds: [102, 103] }),
			file({ path: 'b/4' }),
			file({ path: 'b/5', leftOut: true })
		];
		const sorted = sortFiles(files);
		expect(sorted.check.map((f) => f.path)).toEqual(['b/2', 'b/3', 'b/4']);
		expect(sorted.matched.map((f) => f.path)).toEqual(['b/1']);
		expect(sorted.leftOut.map((f) => f.path)).toEqual(['b/5']);
		expect(sorted.shared).toBe(true);
	});
});

it('imports the matched files only', () => {
	const files = [file({ path: 'b/1', episodeIds: [101, 102] }), file({ path: 'b/2' }), file({ path: 'b/3', leftOut: true })];
	expect(importRequest(files)).toEqual({ files: [{ path: 'b/1', episode_ids: [101, 102] }] });
	expect(files.map(pickOf)).toEqual([101, '', 'none']);
});

it('names a file by its place in the download', () => {
	expect(pathInDownload('batch/Season 1/01.mkv')).toBe('Season 1/01.mkv');
	expect(pathInDownload('01.mkv')).toBe('01.mkv');
});
