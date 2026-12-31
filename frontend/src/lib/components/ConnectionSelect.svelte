<script lang="ts">
  import { environmentShort } from '../selectionScope';
  import { connections } from '../stores';
  import Icon from './Icon.svelte';

  let { value = $bindable() }: { value: number[] } = $props();

  const id = $props.id();
  let button: HTMLButtonElement;
  let list: HTMLDivElement;
  let open = $state(false);
  let search = $state('');

  const chosen = $derived($connections.filter((c) => value.includes(c.id)));
  const shown = $derived(
    $connections.filter((c) =>
      `${c.name} ${c.host} ${environmentShort(c.environment)}`
        .toLowerCase()
        .includes(search.trim().toLowerCase())
    )
  );

  // The dialog scrolls, so the list lies above it and is placed by hand.
  function place() {
    const field = button.getBoundingClientRect();
    const below = innerHeight - field.bottom - 12;
    const above = field.top - 12;
    const up = below < 200 && above > below;
    list.style.left = `${field.left}px`;
    list.style.width = `${field.width}px`;
    list.style.maxHeight = `${Math.min(300, up ? above : below)}px`;
    list.style.top = up ? 'auto' : `${field.bottom + 4}px`;
    list.style.bottom = up ? `${innerHeight - field.top + 4}px` : 'auto';
  }
  const fields = () => [...list.querySelectorAll('input')];

  function keydown(event: KeyboardEvent) {
    // Enter would save the dialog, Escape would close it.
    if (event.key === 'Enter' || event.key === 'Escape') {
      event.preventDefault();
      event.stopPropagation();
      list.hidePopover();
      button.focus();
    }
    const step = { ArrowDown: 1, ArrowUp: -1 }[event.key];
    if (!step) return;
    event.preventDefault();
    const all = fields();
    const at = all.indexOf(event.target as HTMLInputElement);
    all[(at + step + all.length) % all.length]?.focus();
  }
</script>

<svelte:window onresize={() => open && list.hidePopover()} />

<div class="field">
  <span id="{id}-label">Published to</span>
  <button
    bind:this={button}
    type="button"
    class="input multi"
    popovertarget="{id}-list"
    aria-haspopup="dialog"
    aria-expanded={open}
    aria-labelledby="{id}-label {id}-value"
    onkeydown={(event) => {
      if (event.key !== 'ArrowDown') return;
      event.preventDefault();
      list.showPopover();
    }}
  >
    <span id="{id}-value" class="multi-value">
      {#each chosen as connection (connection.id)}
        <span class="multi-item" title={connection.host}>
          {#if connection.environment}<span
              class="environment is-{connection.environment}"
              >{environmentShort(connection.environment)}</span
            >{/if}<span class="ellipsis">{connection.name}</span></span
        >
      {:else}<span class="hint">Choose connections…</span>{/each}
    </span>
    <Icon name="chevronDown" size={14} />
  </button>
  <!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
  <div
    bind:this={list}
    id="{id}-list"
    class="multi-list"
    popover="auto"
    role="group"
    aria-labelledby="{id}-label"
    onbeforetoggle={(event) => {
      if (event.newState === 'open') {
        search = '';
        place();
      }
    }}
    ontoggle={(event) => {
      open = event.newState === 'open';
      if (open) fields()[0]?.focus();
    }}
    onkeydown={keydown}
  >
    {#if $connections.length > 7}
      <input
        class="input"
        aria-label="Find a connection"
        placeholder="Find a connection"
        spellcheck="false"
        bind:value={search}
      />
    {/if}
    {#each shown as connection (connection.id)}
      <label class="multi-row">
        <input type="checkbox" value={connection.id} bind:group={value} />
        <span class="environment is-{connection.environment || 'unset'}"
          >{environmentShort(connection.environment) || 'NOT SET'}</span
        >
        <span class="multi-name">
          <span class="ellipsis">{connection.name}</span>
          <span class="ellipsis hint" title={connection.host}
            >{connection.host}</span
          >
        </span>
      </label>
    {:else}<p class="hint">No name matches.</p>{/each}
  </div>
</div>
