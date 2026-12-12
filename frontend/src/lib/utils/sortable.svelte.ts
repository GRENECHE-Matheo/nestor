// Reorders a list by dragging a handle, with a mouse, a finger or a pen; the up and down arrow keys on the handle move an
// entry too. Rows carry data-sort-id; the list is saved once, when the entry is dropped.
//
// The pointer is followed on the whole window while dragging: the rows move in the page as the entry passes them, and a
// moved element loses the pointer it captured.

export class SortableList {
	/** The entry being dragged. */
	dragging = $state<string | null>(null);
	#draft = $state<string[]>([]);
	#stop: (() => void) | null = null;

	constructor(
		private readonly ids: () => string[],
		private readonly onChange: (ids: string[]) => void
	) {}

	/** The order to show: the one being dragged into, otherwise the saved one. */
	get order(): string[] {
		return this.dragging ? this.#draft : this.ids();
	}

	start(event: PointerEvent, id: string, list: HTMLElement | null) {
		if (event.button !== 0 || !list) return;
		event.preventDefault();
		this.#stop?.();
		this.#draft = this.ids();
		this.dragging = id;
		const move = (moved: PointerEvent) => this.#move(moved, list);
		const end = () => this.#end();
		window.addEventListener('pointermove', move);
		window.addEventListener('pointerup', end);
		window.addEventListener('pointercancel', end);
		this.#stop = () => {
			window.removeEventListener('pointermove', move);
			window.removeEventListener('pointerup', end);
			window.removeEventListener('pointercancel', end);
			this.#stop = null;
		};
	}

	/** Puts the dragged entry where the pointer is: after every other row whose middle is above it. */
	#move(event: PointerEvent, list: HTMLElement) {
		const dragging = this.dragging;
		if (!dragging) return;
		const others = [...list.querySelectorAll<HTMLElement>('[data-sort-id]')].filter((row) => row.dataset['sortId'] !== dragging);
		const index = others.filter((row) => {
			const box = row.getBoundingClientRect();
			return box.top + box.height / 2 < event.clientY;
		}).length;
		const next = this.#draft.filter((id) => id !== dragging);
		next.splice(index, 0, dragging);
		if (next.join('\n') !== this.#draft.join('\n')) this.#draft = next;
	}

	#end() {
		this.#stop?.();
		if (!this.dragging) return;
		const result = this.#draft;
		this.dragging = null;
		if (result.join('\n') !== this.ids().join('\n')) this.onChange(result);
	}

	key(event: KeyboardEvent, id: string) {
		if (event.key !== 'ArrowUp' && event.key !== 'ArrowDown') return;
		event.preventDefault();
		const ids = this.ids();
		const from = ids.indexOf(id);
		const to = from + (event.key === 'ArrowUp' ? -1 : 1);
		if (from < 0 || to < 0 || to >= ids.length) return;
		const next = ids.filter((entry) => entry !== id);
		next.splice(to, 0, id);
		this.onChange(next);
	}
}
