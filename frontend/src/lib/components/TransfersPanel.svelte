<script lang="ts">
  import { attempt } from '../actions';
  import {
    groupTransfers,
    isActiveTransfer,
    pageItems,
    transferNeedsAttention,
  } from '../activityGroups';
  import { formatBytes } from '../deploymentUtils';
  import type { IconName } from '../icons';
  import { connections, manualTransfers } from '../stores';
  import type { TransferDTO } from '../types';
  import {
    cancelTransfer,
    clearTransferHistory,
    removeTransfer,
    resolveTransferConflict,
    retryTransfer,
  } from '../wailsjs';
  import Icon from './Icon.svelte';
  import Pager from './Pager.svelte';

  let connectionId = $state(0);
  let show = $state('all');
  let search = $state('');
  let page = $state(0);

  const SHOW: [string, string, (item: TransferDTO) => boolean][] = [
    ['all', 'All', () => true],
    ['active', 'In progress', (item) => isActiveTransfer(item.status)],
    [
      'attention',
      'Needs attention',
      (item) => transferNeedsAttention(item.status),
    ],
    ['finished', 'Finished', (item) => !isActiveTransfer(item.status)],
  ];

  const scoped = $derived(
    $manualTransfers.filter(
      (item) => !connectionId || item.connectionId === connectionId
    )
  );
  /** Batches stay together, and inside a batch the open questions come first. */
  const ORDER: Record<string, number> = {
    Waiting: 0,
    Running: 1,
    Queued: 2,
    Failed: 3,
    Interrupted: 4,
  };
  const rows = $derived.by(() => {
    const accept = SHOW.find(([id]) => id === show)![2];
    const wanted = search.trim().toLowerCase();
    return groupTransfers(scoped).flatMap((group) =>
      group.entries
        .filter(
          (item) =>
            accept(item) &&
            `${item.remotePath} ${item.localPath} ${item.connectionName} ${item.status}`
              .toLowerCase()
              .includes(wanted)
        )
        .sort((a, b) => (ORDER[a.status] ?? 5) - (ORDER[b.status] ?? 5))
        .map((item) => ({ item, group }))
    );
  });
  const shown = $derived(pageItems(rows, page));

  $effect(() => {
    void connectionId;
    void show;
    void search;
    page = 0;
  });
  // Clearing the history can remove the page that is shown.
  $effect(() => {
    if (page > 0 && page * 50 >= rows.length) page--;
  });

  const icon = (status: string): IconName =>
    status === 'Completed'
      ? 'success'
      : status === 'Running'
        ? 'loader'
        : transferNeedsAttention(status)
          ? 'warning'
          : 'clock';
</script>

<div class="toolbar">
  <select class="input" aria-label="Connection" bind:value={connectionId}>
    <option value={0}>All connections</option>
    {#each $connections as c}<option value={c.id}>{c.name}</option>{/each}
  </select>
  <select class="input" aria-label="Show" bind:value={show}>
    {#each SHOW as [id, label, accept]}<option value={id}
        >{label} ({scoped.filter(accept).length})</option
      >{/each}
  </select>
  <input
    class="input grow"
    data-find
    aria-label="Find a transfer"
    placeholder="Find a file"
    bind:value={search}
  />
  <button
    type="button"
    class="btn"
    disabled={!scoped.some((item) => !isActiveTransfer(item.status))}
    title="Removes finished entries from this list. The files are kept."
    onclick={() =>
      attempt('Could not clear the list', () =>
        clearTransferHistory(connectionId)
      )}>Clear finished</button
  >
</div>
{#if rows.length}
  <div class="scroll table-scroll">
    <table class="grid">
      <thead
        ><tr
          ><th>File</th><th>Status</th><th class="number">Size</th><th
            ><span class="sr-only">Actions</span></th
          ></tr
        ></thead
      >
      <tbody>
        {#each shown as { item, group }, index (item.id)}
          {#if index === 0 || shown[index - 1].group.id !== group.id}
            <tr class="group-row"
              ><td colspan="4"
                >{group.label}, {group.connectionName}, {group.entries.length}
                {group.entries.length === 1 ? 'file' : 'files'}</td
              ></tr
            >
          {/if}
          <tr>
            <td>
              <details>
                <summary
                  ><span class="cell-icon"
                    ><Icon
                      name={item.direction.toLowerCase().includes('upload')
                        ? 'upload'
                        : 'download'}
                      size={13}
                    /><span class="mono break">{item.remotePath}</span></span
                  ></summary
                >
                <p class="hint selectable">
                  On this PC: {item.localPath}{#if item.verification}<br
                    />Checked by: {item.verification}{/if}
                </p>
              </details>
              {#if item.error}<p class="is-danger selectable">
                  {item.error}
                </p>{/if}
            </td>
            <td class="nowrap"
              ><span
                class={[
                  'status',
                  {
                    'is-danger': ['Failed', 'Interrupted'].includes(
                      item.status
                    ),
                    'is-warning': item.status === 'Waiting',
                    'is-success': item.status === 'Completed',
                  },
                ]}
                ><Icon
                  name={icon(item.status)}
                  size={13}
                  spin={item.status === 'Running'}
                />{item.status === 'Waiting'
                  ? 'File exists'
                  : item.status}</span
              ></td
            >
            <td class="number nowrap"
              >{#if isActiveTransfer(item.status) && item.total > 0}<progress
                  aria-label="Progress of {item.remotePath}"
                  max={item.total}
                  value={item.bytes}
                ></progress>
              {/if}{formatBytes(item.bytes)}{item.total > 0 &&
              item.bytes !== item.total
                ? ` of ${formatBytes(item.total)}`
                : ''}</td
            >
            <td class="nowrap">
              <span class="inline-actions">
                {#if item.status === 'Waiting'}
                  {#each [['Skip', 'Keep existing'], ['Rename', 'Use a new name'], ['Overwrite', 'Replace']] as [policy, label]}
                    <button
                      type="button"
                      class="link"
                      onclick={() =>
                        attempt('Could not continue', () =>
                          resolveTransferConflict(item.id, policy)
                        )}>{label}</button
                    >
                  {/each}
                {/if}
                {#if isActiveTransfer(item.status)}
                  <button
                    type="button"
                    class="link"
                    onclick={() =>
                      attempt('Could not cancel', () =>
                        cancelTransfer(item.id)
                      )}>Cancel</button
                  >
                {:else}
                  {#if ['Failed', 'Interrupted', 'Cancelled'].includes(item.status)}
                    <button
                      type="button"
                      class="link"
                      onclick={() =>
                        attempt('Could not retry', () =>
                          retryTransfer(item.id)
                        )}>Retry</button
                    >
                  {/if}
                  <button
                    type="button"
                    class="link"
                    aria-label="Remove {item.remotePath} from the list"
                    onclick={() =>
                      attempt('Could not remove', () =>
                        removeTransfer(item.id)
                      )}>Remove</button
                  >
                {/if}
              </span>
            </td>
          </tr>
        {/each}
      </tbody>
    </table>
  </div>
  <Pager bind:page total={rows.length} />
{:else}
  <div class="empty">
    {scoped.length
      ? 'No transfer matches.'
      : 'No transfers. Upload or download files under Server files.'}
  </div>
{/if}
