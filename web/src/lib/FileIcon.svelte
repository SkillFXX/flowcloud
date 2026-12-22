<script>
	import { Folder, File, FileText, FileSpreadsheet, Presentation, Image, Film, Music, Archive, FileType, PenTool } from '@lucide/svelte';
	let { name, dir = false, size = 20 } = $props();

	const types = [
		[/\.(docx?|odt|rtf|txt|md)$/i, FileText, '#5b9bf5'],
		[/\.(xlsx?|ods|csv)$/i, FileSpreadsheet, '#4cb782'],
		[/\.(pptx?|odp)$/i, Presentation, '#f0954a'],
		[/\.pdf$/i, FileType, '#ef6a62'],
		[/\.excalidraw$/i, PenTool, '#8b7cf6'],
		[/\.(jpe?g|png|gif|webp|heic|heif|avif|tiff?|svg)$/i, Image, '#ef6a62'],
		[/\.(mp4|mov|m4v|avi|mkv|webm|3gp|mts)$/i, Film, '#b58af2'],
		[/\.(mp3|flac|wav|ogg|m4a)$/i, Music, '#e879b9'],
		[/\.(zip|tar|gz|7z|rar)$/i, Archive, '#c9a227']
	];
	const kind = $derived(dir ? [null, Folder, 'var(--accent)'] : (types.find(([re]) => re.test(name)) ?? [null, File, 'var(--muted)']));
	const Icon = $derived(kind[1]);
</script>

<Icon {size} color={kind[2]} fill={dir ? 'currentColor' : 'none'} style="flex: none; color: {kind[2]}" />
