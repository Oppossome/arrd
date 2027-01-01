import type { TitleRequest } from '../api/types';
import type { Tone } from './status';

export const requestStatus: Record<TitleRequest['status'], { label: string; tone: Tone }> = {
	pending: { label: 'Pending', tone: 'warning' },
	approved: { label: 'Approved', tone: 'info' },
	declined: { label: 'Declined', tone: 'danger' },
	available: { label: 'Available', tone: 'success' }
};

export const seasonName = (n: number) => (n === 0 ? 'Specials' : `Season ${n}`);

/** What waits for a decision comes first; the server's order is kept otherwise. */
export const pendingFirst = (requests: TitleRequest[]) =>
	requests.toSorted((a, b) => Number(b.status === 'pending') - Number(a.status === 'pending'));

export const pendingCount = (requests: TitleRequest[]) => requests.filter((r) => r.status === 'pending').length;

/** Seasons in order, specials last. */
export const compareSeasons = (a: number, b: number) => (a === 0 ? 1 : b === 0 ? -1 : a - b);

/** The unticked seasons after season n is ticked or unticked. */
export const toggleSkipped = (skipped: number[], n: number, checked: boolean) =>
	checked ? skipped.filter((s) => s !== n) : [...skipped, n];
