<script lang="ts" generics="T extends { id: number }">
  import type { Snippet } from 'svelte';
  import type { MenuItem, PaneName } from '../workspace';
  import { openMenu } from './ContextMenu.svelte';

  interface Props {
    pane: PaneName;
    title: string;
    rows: T[];
    selectedId: number | null;
    /** Reads a row aloud as one sentence. */
    describe: (row: T) => string;
    onselect: (row: T) => void;
    onopen?: (row: T) => void;
    onedit?: (row: T) => void;
    ondelete?: (row: T) => void;
    menu: (row: T) => MenuItem[];
    /** Shows only the heading, to leave room for a review or a running deployment. */
    collapsed?: boolean;
    onexpand?: () => void;
    tools?: Snippet;
    toolbar?: Snippet;
    row: Snippet<[T]>;
    empty: Snippet;
    footer?: Snippet;
  }
  let {
    pane,
    title,
    rows,
    selectedId,
    describe,
    onselect,
    onopen,
    onedit,
    ondelete,
    menu,
    collapsed = false,
    onexpand,
    tools,
    toolbar,
    row,
    empty,
    footer,
  }: Props = $props();

  let list: HTMLDivElement | undefined = $state();
  const index = $derived(rows.findIndex((item) => item.id === selectedId));
  const current = $derived(rows[index]);

  $effect(() => {
    if (index >= 0) list?.children[index]?.scrollIntoView({ block: 'nearest' });
  });

  function keydown(event: KeyboardEvent) {
    if (!rows.length || event.ctrlKey || event.altKey || event.metaKey) return;
    const page = 8;
    const target = {
      ArrowDown: index + 1,
      ArrowUp: index < 0 ? 0 : index - 1,
      PageDown: index + page,
      PageUp: index - page,
      Home: 0,
      End: rows.length - 1,
    }[event.key];
    if (target !== undefined) {
      event.preventDefault();
      onselect(rows[Math.min(rows.length - 1, Math.max(0, target))]);
      return;
    }
    const action = { Enter: onopen, F2: onedit, Delete: ondelete }[event.key];
    if (!action || !current) return;
    event.preventDefault();
    action(current);
  }
</script>

<section class="pane" data-pane={pane} aria-label={title}>
  <header class="pane-header">
    {#if collapsed}
      <button type="button" class="pane-expand" data-focus onclick={onexpand}
        ><h2>{title}</h2>
        <span class="ellipsis">{current ? describe(current) : 'None'}</span
        ></button
      >
    {:else}
      <h2>{title}</h2>
      <div class="pane-tools">{@render tools?.()}</div>
    {/if}
  </header>
  {#if !collapsed}
    {#if toolbar}<div class="toolbar">{@render toolbar()}</div>{/if}
    {#if rows.length}
      <div
        bind:this={list}
        class="list"
        role="listbox"
        tabindex="0"
        data-focus
        aria-label={title}
        aria-activedescendant={current ? `${pane}-${current.id}` : undefined}
        onkeydown={keydown}
        oncontextmenu={(event) =>
          current && openMenu(event, describe(current), menu(current))}
      >
        {#each rows as item (item.id)}
          <!-- The list handles the keys for all of its rows. -->
          <!-- svelte-ignore a11y_click_events_have_key_events -->
          <div
            id="{pane}-{item.id}"
            class="row"
            role="option"
            tabindex="-1"
            aria-selected={item.id === selectedId}
            aria-label={describe(item)}
            onclick={() => {
              onselect(item);
              list?.focus();
            }}
            ondblclick={() => onopen?.(item)}
            oncontextmenu={(event) => {
              onselect(item);
              list?.focus();
              openMenu(event, describe(item), menu(item));
            }}
          >
            {@render row(item)}
          </div>
        {/each}
      </div>
    {:else}
      <div class="empty">{@render empty()}</div>
    {/if}
    {@render footer?.()}
  {/if}
</section>
