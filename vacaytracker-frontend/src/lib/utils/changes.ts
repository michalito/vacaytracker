/** The fields that should change, also in nested objects. A list changes as a whole. */
export type Changes<T> = {
	[K in keyof T]?: T[K] extends unknown[] ? T[K] : T[K] extends object ? Changes<T[K]> : T[K];
};

const isObject = (value: unknown): value is Record<string, unknown> =>
	typeof value === 'object' && value !== null && !Array.isArray(value);

/**
 * What an admin changed in a form. Sending only that to the API keeps what another admin has changed
 * since the form was loaded.
 */
export function changesBetween<T extends object>(before: T, after: T): Changes<T> {
	const changes: Record<string, unknown> = {};
	for (const [key, value] of Object.entries(after)) {
		const old = before[key as keyof T];
		if (isObject(value) && isObject(old)) {
			const nested = changesBetween(old, value);
			if (Object.keys(nested).length > 0) changes[key] = nested;
		} else if (JSON.stringify(value) !== JSON.stringify(old)) {
			changes[key] = value;
		}
	}
	return changes as Changes<T>;
}

/** A copy of `values` with the changes from `changesBetween` */
export function withChanges<T extends object>(values: T, changes: Changes<T>): T {
	const result = { ...values } as Record<string, unknown>;
	for (const [key, change] of Object.entries(changes)) {
		const value = result[key];
		result[key] = isObject(change) && isObject(value) ? withChanges(value, change) : change;
	}
	return result as T;
}
