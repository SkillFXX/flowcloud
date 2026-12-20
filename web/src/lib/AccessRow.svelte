<script>
	import { t } from './i18n.svelte.js';
	// Une personne ou un groupe qui a accès, avec son droit.
	import { X } from '@lucide/svelte';
	import Avatar from './Avatar.svelte';

	let { username = '', name, group = false, canWrite, note = '', problem = '', manage = true, onright, onremove } = $props();
</script>

<li>
	<Avatar {username} {group} />
	<span class="who">
		<span>{name}</span>
		{#if group || note}<span class="muted small">{[group ? t('share.group') : '', note].filter(Boolean).join(' · ')}</span>{/if}
		{#if problem}<span class="error small">{problem}</span>{/if}
	</span>
	{#if manage}
		<select aria-label={t('share.right_of', { name })} value={canWrite ? 'w' : 'r'} onchange={(e) => onright(e.currentTarget.value === 'w')}>
			<option value="r">{t('share.read')}</option>
			<option value="w">{t('common.edit')}</option>
		</select>
		<button type="button" class="icon" aria-label={t('admin.remove_named', { name })} title={t('share.remove_access')} onclick={onremove}><X size={19} /></button>
	{:else}
		<span class="muted">{canWrite ? t('common.edit') : t('share.read')}</span>
	{/if}
</li>

<style>
	li {
		display: flex;
		align-items: center;
		gap: 0.8rem;
		padding: 0.45rem 0;
	}
	.who {
		flex: 1;
		min-width: 0;
		display: flex;
		flex-direction: column;
		overflow-wrap: anywhere;
	}
	.small {
		font-size: 0.85rem;
	}
</style>
