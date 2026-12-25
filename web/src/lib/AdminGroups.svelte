<script>
	import { t } from './i18n.svelte.js';
	import { Pencil, Plus, Trash2, X } from '@lucide/svelte';
	import { api } from './api.js';
	import { display, loadPeople } from './people.svelte.js';
	import Modal from './Modal.svelte';
	import Avatar from './Avatar.svelte';

	let { onchange } = $props();
	let users = $state([]);
	let groups = $state(null);
	let dialog = $state(null); // { id, name } ; sans id : nouveau groupe
	let error = $state('');

	const load = async () => ([users, groups] = await Promise.all([api('GET', '/users'), api('GET', '/groups'), loadPeople()]));
	load().catch((e) => (error = e.message));

	async function run(action) {
		try {
			await action();
			dialog = null;
			error = '';
		} catch (e) {
			if (dialog) dialog.error = e.message;
			else error = e.message;
		}
		await load().catch((e) => (error = e.message));
		await onchange();
	}
	function submit(event) {
		event.preventDefault();
		run(() => (dialog.id ? api('PUT', `/groups/${dialog.id}`, { name: dialog.name }) : api('POST', '/groups', { name: dialog.name })));
	}
	const setMember = (group, username, remove = false) => run(() => api('PUT', `/groups/${group.id}/members`, { username, remove }));
	const removeGroup = (group) => confirm(t('admin.confirm_delete_group', { name: group.name })) && run(() => api('DELETE', `/groups/${group.id}`));
</script>

<header>
	<h3>{t('settings.groups')}</h3>
	<button class="primary" onclick={() => (dialog = { name: '' })}><Plus size={18} />{t('admin.new_group')}</button>
</header>
{#if error}<p class="error" role="alert">{error}</p>{/if}

{#each groups ?? [] as group (group.id)}
	<section class="card">
		<div class="head">
			<h4>{group.name}</h4>
			<button class="icon" title={t('common.rename')} aria-label={t('common.rename')} onclick={() => (dialog = { id: group.id, name: group.name })}><Pencil size={17} /></button>
			<button class="icon danger" title={t('common.delete')} aria-label={t('common.delete')} onclick={() => removeGroup(group)}><Trash2 size={17} /></button>
		</div>
		<div class="members">
			{#each group.members as name (name)}
				<span class="member">
					<Avatar username={name} size={1.7} />{display(name)}
					<button class="icon" aria-label={t('admin.remove_named', { name: display(name) })} title={t('admin.remove_from_group')} onclick={() => setMember(group, name, true)}><X size={15} /></button>
				</span>
			{/each}
			<select
				aria-label={t('admin.add_member')}
				onchange={(e) => {
					if (e.currentTarget.value) setMember(group, e.currentTarget.value);
					e.currentTarget.value = '';
				}}
			>
				<option value="">{t('admin.add_member_option')}</option>
				{#each users.filter((u) => !group.members.includes(u.username)) as u (u.id)}<option value={u.username}>{display(u.username)}</option>{/each}
			</select>
		</div>
	</section>
{:else}
	{#if groups}<p class="muted">{t('admin.no_groups')}</p>{/if}
{/each}

{#if dialog}
	<Modal title={dialog.id ? t('admin.rename_group') : t('admin.new_group')} onclose={() => (dialog = null)}>
		<form onsubmit={submit}>
			<!-- svelte-ignore a11y_autofocus -->
			<input type="text" placeholder={t('admin.group_placeholder')} aria-label={t('admin.group_name')} required autofocus bind:value={dialog.name} />
			<button class="primary">{t('common.confirm')}</button>
			{#if dialog.error}<p class="error" role="alert">{dialog.error}</p>{/if}
		</form>
	</Modal>
{/if}

<style>
	section {
		padding: 0.6rem 1rem 1rem;
		margin-bottom: 0.8rem;
	}
	.head {
		display: flex;
		align-items: center;
	}
	h4 {
		flex: 1;
		margin: 0;
		font-size: 1rem;
		overflow-wrap: anywhere;
	}
	.members {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.5rem;
		margin-top: 0.4rem;
	}
	.member {
		display: flex;
		align-items: center;
		gap: 0.45rem;
		padding: 0.2rem 0.2rem 0.2rem 0.3rem;
		border: 1px solid var(--line);
		border-radius: 999px;
	}
	.member .icon {
		width: 1.8rem;
		min-height: 1.8rem;
	}
	select {
		min-height: 2.2rem;
	}
	form {
		display: flex;
		flex-direction: column;
		gap: 0.7rem;
	}
	form p {
		margin: 0;
	}
</style>
