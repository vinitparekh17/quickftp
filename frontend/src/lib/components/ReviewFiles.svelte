<script lang="ts">
  import { pageItems } from '../activityGroups';
  import { formatBytes, formatDateTime } from '../deploymentUtils';
  import type { IconName } from '../icons';
  import { press } from '../press';
  import { keptReason, OUTCOMES, type Outcome } from '../reviewList';
  import type { ReviewFileDTO } from '../types';
  import Icon from './Icon.svelte';
  import Pager from './Pager.svelte';

  let { groups }: { groups: Record<Outcome, ReviewFileDTO[]> } = $props();

  let shown = $state<Outcome | ''>('');
  let search = $state('');
  let page = $state(0);

  const LOOK: Record<Outcome, { icon: IconName; label: string }> = {
    deleted: { icon: 'trash', label: 'Deleted' },
    replaced: { icon: 'refresh', label: 'Replaced' },
    new: { icon: 'plus', label: 'New' },
    kept: { icon: 'check', label: 'Kept' },
  };
  const total = $derived(
    OUTCOMES.reduce((sum, outcome) => sum + groups[outcome].length, 0)
  );
  // An emptied group must not leave an empty list behind.
  const filter = $derived(shown && groups[shown].length ? shown : '');
  const rows = $derived.by(() => {
    const wanted = search.trim().toLowerCase();
    return OUTCOMES.filter((outcome) => !filter || outcome === filter).flatMap(
      (outcome) =>
        groups[outcome]
          .filter((file) => file.path.toLowerCase().includes(wanted))
          .map((file) => ({ file, outcome }))
    );
  });
  $effect(() => {
    void rows;
    page = 0;
  });
</script>

{#snippet count(outcome: Outcome | '', label: string, number: number)}
  <button
    type="button"
    class={['count', outcome === 'deleted' && number && 'is-danger']}
    aria-pressed={filter === outcome}
    disabled={!number}
    {...press(() => (shown = outcome))}
    ><strong>{number.toLocaleString()}</strong> {label}</button
  >
{/snippet}

<section class="review-files" aria-label="Files">
  <div class="counts">
    {@render count('', 'files', total)}
    {#each OUTCOMES as outcome (outcome)}
      {@render count(
        outcome,
        LOOK[outcome].label.toLowerCase(),
        groups[outcome].length
      )}
    {/each}
    <input
      class="input small grow"
      data-find
      aria-label="Find a file"
      placeholder="Find a file"
      bind:value={search}
    />
  </div>
  {#if rows.length}
    <table class="grid">
      <thead
        ><tr
          ><th>Change</th><th>File</th><th class="number">Build</th><th
            class="number">On the server</th
          ></tr
        ></thead
      >
      <tbody>
        {#each pageItems(rows, page) as { file, outcome } (file.path)}
          <tr>
            <td class={['nowrap', outcome === 'deleted' && 'is-danger']}
              ><Icon name={LOOK[outcome].icon} size={12} />
              {LOOK[outcome].label}</td
            >
            <td class="mono selectable break"
              >{file.path}{#if outcome === 'kept'}<span class="reason"
                  >{keptReason(file)}</span
                >{/if}</td
            >
            <td class="number nowrap"
              >{file.change === 'extra' ? '' : formatBytes(file.size)}</td
            >
            <td
              class="number nowrap"
              title={file.modified
                ? `Changed ${formatDateTime(file.modified)}`
                : undefined}
              >{file.change === 'new' ? '' : formatBytes(file.serverSize)}</td
            >
          </tr>
        {/each}
      </tbody>
    </table>
    <Pager bind:page total={rows.length} />
  {:else}
    <p class="hint">No file matches.</p>
  {/if}
</section>
