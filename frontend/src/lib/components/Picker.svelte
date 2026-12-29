<script lang="ts" generics="T extends { id: number }">
  import { onMount, untrack, type Snippet } from 'svelte';
  import { fade } from '../motion';
  import { press } from '../press';
  import type { MenuItem } from '../workspace';
  import { openMenu } from './ContextMenu.svelte';
  import Icon from './Icon.svelte';

  interface Props {
    label: string;
    groups: { title?: string; rows: T[] }[];
    selectedId: number | null;
    /** The text that is searched and read aloud. */
    describe: (row: T) => string;
    onpick: (row: T) => void;
    onedit: (row: T) => void;
    ondelete: (row: T) => void;
    menu: (row: T) => MenuItem[];
    /** Gives the focus back only if it is told to. */
    onclose: (returnFocus: boolean) => void;
    row: Snippet<[T]>;
    empty: string;
    footer: Snippet;
  }
  let {
    label,
    groups,
    selectedId,
    describe,
    onpick,
    onedit,
    ondelete,
    menu,
    onclose,
    row,
    empty,
    footer,
  }: Props = $props();

  const id = $props.id();
  let element: HTMLDivElement;
  let input: HTMLInputElement;
  let search = $state('');
  let activeId: number | null = $state(null);

  const shown = $derived(
    groups
      .map((group) => ({
        ...group,
        rows: group.rows.filter((item) =>
          describe(item).toLowerCase().includes(search.trim().toLowerCase())
        ),
      }))
      .filter((group) => group.rows.length)
  );
  const rows = $derived(shown.flatMap((group) => group.rows));
  const active = $derived(
    rows.find((item) => item.id === (activeId ?? selectedId)) ?? rows[0]
  );

  // The rows in sight are drawn at once, the rest after the picker has opened.
  let drawn = $state(
    untrack(
      () =>
        14 +
        Math.max(
          0,
          rows.findIndex((r) => r.id === selectedId)
        )
    )
  );

  const reveal = () =>
    element
      .querySelector('[data-active]')
      ?.scrollIntoView({ block: 'nearest' });
  onMount(() => {
    input.focus();
    reveal();
    const timer = setTimeout(() => (drawn = Infinity), 170);
    return () => clearTimeout(timer);
  });

  /** Closed by its own button or key: the focus goes back to the button. */
  function vanish(node: HTMLElement) {
    if (node.contains(document.activeElement))
      node.parentElement?.querySelector<HTMLElement>('button')?.focus();
    return fade(node);
  }

  function choose(item: T) {
    onclose(true);
    onpick(item);
  }
  function leave(action: (item: T) => void, item: T) {
    onclose(true);
    action(item);
  }
  /** Entries that lead somewhere else close the picker first. */
  const items = (item: T): MenuItem[] =>
    menu(item).map((entry) =>
      entry.staysOpen
        ? entry
        : { ...entry, run: () => leave(() => entry.run(), item) }
    );

  function keydown(event: KeyboardEvent) {
    drawn = Infinity;
    if (event.key === 'Escape') {
      event.preventDefault();
      event.stopPropagation();
      return onclose(true);
    }
    if (event.target !== input || !active) return;
    const index = rows.indexOf(active);
    const target = {
      ArrowDown: (index + 1) % rows.length,
      ArrowUp: (index - 1 + rows.length) % rows.length,
      PageDown: Math.min(rows.length - 1, index + 8),
      PageUp: Math.max(0, index - 8),
    }[event.key];
    if (target !== undefined) {
      event.preventDefault();
      activeId = rows[target].id;
      requestAnimationFrame(reveal);
    } else if (event.key === 'Enter') {
      event.preventDefault();
      choose(active);
    } else if (event.key === 'F2') {
      event.preventDefault();
      leave(onedit, active);
    } else if (event.key === 'Delete' && !search) {
      event.preventDefault();
      leave(ondelete, active);
    }
  }
</script>

<svelte:window
  onpointerdown={(event) => {
    const target = event.target as Element;
    if (
      !element.inert &&
      !element.parentElement?.contains(target) &&
      !target.closest('.context-menu')
    )
      onclose(false);
  }}
/>

<!-- svelte-ignore a11y_no_static_element_interactions -->
<div
  bind:this={element}
  class="picker"
  out:vanish|global
  onkeydown={keydown}
  onfocusout={(event) => {
    const next = event.relatedTarget as Element | null;
    if (
      next &&
      !element.inert &&
      !element.contains(next) &&
      !next.closest('.context-menu')
    )
      onclose(false);
  }}
>
  <div class="picker-search">
    <Icon name="search" size={14} />
    <input
      bind:this={input}
      bind:value={search}
      oninput={() => (activeId = rows[0]?.id ?? null)}
      role="combobox"
      aria-label={label}
      aria-expanded="true"
      aria-autocomplete="list"
      aria-controls="{id}-list"
      aria-activedescendant={active ? `${id}-${active.id}` : undefined}
      placeholder={label}
      spellcheck="false"
      oncontextmenu={(event) =>
        active && openMenu(event, describe(active), items(active))}
    />
  </div>
  <div class="picker-list" id="{id}-list" role="listbox" aria-label={label}>
    {#each shown as group (group.title ?? '')}
      {#if group.title}<div class="picker-title" role="presentation">
          {group.title}
        </div>{/if}
      {#each group.rows.slice(0, drawn) as item (item.id)}
        <!-- The search field has the focus and handles the keys. -->
        <!-- svelte-ignore a11y_click_events_have_key_events -->
        <div
          id="{id}-{item.id}"
          class="picker-row"
          role="option"
          tabindex="-1"
          aria-selected={item.id === selectedId}
          aria-label={describe(item)}
          data-active={item.id === active?.id ? '' : undefined}
          onmousemove={() => (activeId = item.id)}
          {...press(() => choose(item))}
          oncontextmenu={(event) => {
            activeId = item.id;
            openMenu(event, describe(item), items(item));
          }}
        >
          <span class="picker-check"
            >{#if item.id === selectedId}<Icon
                name="check"
                size={14}
              />{/if}</span
          >
          {@render row(item)}
          <button
            type="button"
            class="icon-button picker-more"
            tabindex="-1"
            aria-label="More for {describe(item)}"
            onmousedown={(event) => {
              event.preventDefault();
              event.stopPropagation();
            }}
            onclick={(event) => openMenu(event, describe(item), items(item))}
            ><Icon name="more" size={15} /></button
          >
        </div>
      {/each}
    {:else}
      <p class="picker-empty">{search ? 'No name matches.' : empty}</p>
    {/each}
  </div>
  <div class="picker-footer">{@render footer()}</div>
</div>
