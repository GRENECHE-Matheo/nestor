<script lang="ts">
	import { m } from '#lib/paraglide/messages.js';
	import { debounced } from '#lib/utils/ws.js';

	let { notes, onChange }: { notes: string; onChange: (notes: string) => void } = $props();

	let text = $state('');
	let editing = false;

	// Follows saved notes (another tab, another device) unless the user is typing here.
	$effect(() => {
		if (!editing) text = notes;
	});

	const save = debounced((value: string) => {
		editing = false;
		onChange(value);
	}, 800);
</script>

<textarea
	class="h-full min-h-28 w-full resize-none rounded-lg bg-transparent text-sm leading-relaxed outline-none placeholder:text-muted-foreground/70"
	placeholder={m.home_notes_placeholder()}
	aria-label={m.home_widget_notes()}
	maxlength={20000}
	value={text}
	oninput={(event) => {
		editing = true;
		text = event.currentTarget.value;
		save(text);
	}}></textarea>
