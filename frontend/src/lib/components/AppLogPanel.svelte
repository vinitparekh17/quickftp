<script lang="ts">
  import { copyText } from '../actions';
  import { pageItems } from '../activityGroups';
  import { activityLogs } from '../stores';
  import Pager from './Pager.svelte';

  let category = $state('All');
  let search = $state('');
  let progress = $state(false);
  let page = $state(0);

  const visible = $derived(
    $activityLogs.filter(
      (item) =>
        (progress || item.level !== 'PROGRESS') &&
        (category === 'All' ||
          item.category === category ||
          (category === 'Errors' && item.level === 'ERROR')) &&
        `${item.message} ${item.category} ${item.level}`
          .toLowerCase()
          .includes(search.trim().toLowerCase())
    )
  );
  $effect(() => {
    void category;
    void search;
    void progress;
    page = 0;
  });
</script>

<div class="toolbar">
  <select class="input" aria-label="Category" bind:value={category}>
    {#each ['All', 'Errors', 'Build', 'Deployment', 'Backup', 'Transfer'] as option}<option
        >{option}</option
      >{/each}
  </select>
  <input
    class="input grow"
    data-find
    aria-label="Find in the application log"
    placeholder="Find in the application log"
    bind:value={search}
  />
  <label class="check"
    ><input type="checkbox" bind:checked={progress} /><span>Progress</span
    ></label
  >
  <button
    type="button"
    class="btn"
    disabled={!visible.length}
    onclick={() =>
      copyText(
        visible
          .map(
            (item) =>
              `${new Date(item.timestamp).toLocaleString()} [${item.category}/${item.level}] ${item.message}`
          )
          .join('\n'),
        'Application log'
      )}>Copy</button
  >
  <button
    type="button"
    class="btn"
    disabled={!$activityLogs.length}
    title="Clears this list only. The logs of your deployments are kept."
    onclick={() => ($activityLogs = [])}>Clear</button
  >
</div>
{#if visible.length}
  <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
  <div class="log" tabindex="0" role="region" aria-label="Application log">
    {#each pageItems(visible, page) as item}<div
        class={['log-line', { 'is-stderr': item.level === 'ERROR' }]}
      >
        {new Date(item.timestamp).toLocaleTimeString()}
        {item.category}
        {item.message}
      </div>{/each}
  </div>
  <Pager bind:page total={visible.length} />
{:else}
  <div class="empty">
    {$activityLogs.length
      ? 'No entry matches.'
      : 'Nothing has happened since QuickFTP started.'}
  </div>
{/if}
