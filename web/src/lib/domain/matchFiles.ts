// Matching the files of an unmatched download to episodes. The server says
// what it makes of each file; what the user picks is kept here until they
// import.

import { episodeCode } from '../utils/format';
import type { DownloadFile, DownloadImport, Episode } from '../api/types';

export interface MatchFile {
	path: string;
	size: number;
	/** The episode number in its name, if that gives no season. */
	number?: number;
	/** The episodes it will be imported as. */
	episodeIds: number[];
	/** It is not imported, and that is as it should be. */
	leftOut: boolean;
	/** Matched by the user, or by what told arrd the episode. */
	by?: 'you' | DownloadFile['matched_by'];
	reason: string;
	suggestedId?: number;
}

/** A user's pick: an episode, no episode at all, or undecided. */
export type Pick = number | 'none' | '';

/** What a download's files are matched against. */
export interface MatchContext {
	episodes: Episode[];
	/** Episodes that have a file get the one from this download. */
	replacesFiles: boolean;
}

export const fromServer = (f: DownloadFile): MatchFile => ({
	path: f.path,
	size: f.size,
	number: f.number,
	episodeIds: f.episode_ids,
	leftOut: f.left_out,
	by: f.matched_by,
	reason: f.reason,
	suggestedId: f.suggested_episode_id
});

export const pickOf = (f: MatchFile): Pick => (f.leftOut ? 'none' : (f.episodeIds[0] ?? ''));

const codeOf = (e: Episode) => episodeCode(e.season, e.episode);

/** The codes of the episodes a file is matched to, e.g. "S01E01, S01E02". */
export const matchedCodes = (f: MatchFile, episodes: Episode[]) =>
	episodes
		.filter((e) => f.episodeIds.includes(e.id))
		.map(codeOf)
		.join(', ');

const isOpen = (f: MatchFile) => !f.leftOut && f.episodeIds.length === 0;

export interface SortedFiles {
	/** Without a match, or matched to the same episode as another. */
	check: MatchFile[];
	matched: MatchFile[];
	leftOut: MatchFile[];
	/** Some files share an episode, so nothing can be imported yet. */
	shared: boolean;
}

export function sortFiles(files: MatchFile[]): SortedFiles {
	const uses = new Map<number, number>();
	for (const id of files.flatMap((f) => f.episodeIds)) uses.set(id, (uses.get(id) ?? 0) + 1);
	const sharesOne = (f: MatchFile) => f.episodeIds.some((id) => (uses.get(id) ?? 0) > 1);
	const toCheck = (f: MatchFile) => isOpen(f) || sharesOne(f);
	return {
		check: files.filter(toCheck),
		matched: files.filter((f) => f.episodeIds.length > 0 && !sharesOne(f)),
		leftOut: files.filter((f) => f.leftOut),
		shared: files.some(sharesOne)
	};
}

function picked(f: MatchFile, pick: Pick): MatchFile {
	if (pick === '') return { ...f, episodeIds: [], leftOut: false, by: undefined, reason: 'Not matched yet' };
	if (pick === 'none') return { ...f, episodeIds: [], leftOut: true, by: 'you', reason: 'Your pick' };
	return { ...f, episodeIds: [pick], leftOut: false, by: 'you', reason: 'Your pick' };
}

/** What a file becomes when its number, counted from another file, stands for e. */
function followed(f: MatchFile, e: Episode | undefined, from: number, replacesFiles: boolean): MatchFile {
	if (!e) return { ...f, episodeIds: [], leftOut: false, by: undefined, reason: 'Its number is outside the show’s episodes' };
	if (e.file_path && !replacesFiles)
		return { ...f, episodeIds: [], leftOut: true, by: undefined, reason: `You already have ${codeOf(e)}`, suggestedId: e.id };
	return { ...f, episodeIds: [e.id], leftOut: false, by: 'number', reason: `Counted from file ${from}` };
}

const isSettled = (f: MatchFile) => f.by === 'you' || f.by === 'title' || f.by === 'code';

/**
 * Applies the user's pick for the file at path. Files with a number follow
 * by counting from it through the show's episodes: those after it, up to the
 * next file that is known to break the count, and those before it that have
 * no match. moved is how many changed besides the picked one.
 */
export function pickFile(files: MatchFile[], path: string, pick: Pick, context: MatchContext): { files: MatchFile[]; moved: number } {
	const file = files.find((f) => f.path === path);
	if (!file) return { files, moved: 0 };
	const own = files.map((f) => (f === file ? picked(f, pick) : f));

	const regular = context.episodes.filter((e) => e.season > 0).toSorted((a, b) => a.season - b.season || a.episode - b.episode);
	const start = regular.findIndex((e) => e.id === pick);
	const number = file.number;
	if (start < 0 || number === undefined) return { files: own, moved: 0 };

	const counted = (n: number): Episode | undefined => regular[start + n - number];
	const breaksCount = (f: MatchFile) =>
		f !== file &&
		f.number !== undefined &&
		f.number > number &&
		isSettled(f) &&
		(f.by === 'you' || f.episodeIds[0] !== counted(f.number)?.id);
	const end = Math.min(...files.filter(breaksCount).map((f) => f.number!));

	let moved = 0;
	const out = own.map((f, i) => {
		if (files[i] === file || f.number === undefined || isSettled(f)) return f;
		if (f.number < number ? !isOpen(f) : f.number >= end) return f;
		const next = followed(f, counted(f.number), number, context.replacesFiles);
		if (next.leftOut === f.leftOut && next.episodeIds[0] === f.episodeIds[0]) return f;
		moved++;
		return next;
	});
	return { files: out, moved };
}

export const importRequest = (files: MatchFile[]): DownloadImport => ({
	files: files.filter((f) => f.episodeIds.length > 0).map((f) => ({ path: f.path, episode_ids: f.episodeIds }))
});

/** A file's path within the download's own folder. */
export const pathInDownload = (path: string) => path.split('/').slice(1).join('/') || path;
