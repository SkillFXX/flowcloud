// Annuaire : les noms affichés partout à la place des noms d'utilisateur.
import { api } from './api.js';

export const directory = $state({ people: [] });
export const loadPeople = async () => (directory.people = await api('GET', '/people'));
export const display = (username) => directory.people.find((p) => p.username === username)?.name ?? username;
export const avatarUrl = (username) => {
	const version = directory.people.find((p) => p.username === username)?.avatar;
	return version ? `/api/avatar/${encodeURIComponent(username)}?v=${version}` : '';
};
