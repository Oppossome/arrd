import { useQueryClient } from '@tanstack/svelte-query';
import { keys } from './query';
import type { Session, User } from './types';

/**
 * The signed-in user, from the session the app was loaded with. Call during
 * component initialisation. The server enforces what they may do; this only
 * hides what they can't.
 */
export function useUser(): User | undefined {
	return useQueryClient().getQueryData<Session>(keys.session)?.user;
}

/** Whether the signed-in user only browses and requests. */
export const useIsRequester = (): boolean => useUser()?.role === 'requester';
