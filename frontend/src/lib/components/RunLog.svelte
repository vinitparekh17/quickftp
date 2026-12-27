<script lang="ts">
  import { attempt, copyText, logsDeleted } from '../actions';
  import { activeDeploymentId, deployLogs, deployStatus } from '../stores';
  import type { DeploymentDTO, DeployLog } from '../types';
  import { clearDeploymentLogs, getDeploymentLogs } from '../wailsjs';
  import { ask } from '../workspace';
  import Pager from './Pager.svelte';

  let { run }: { run: DeploymentDTO } = $props();

  const PAGE = 200;
  const id = $derived(run.id);
  /** The output of this session's run is in memory; older output is stored. */
  const live = $derived(
    ($activeDeploymentId ?? -1) === id && $deployLogs.length > 0
  );

  let stored: DeployLog[] = $state.raw([]);
  let total = $state(0);
  let page = $state(0);
  let loading = $state(false);
  let search = $state('');
  let follow = $state(true);
  let element: HTMLDivElement | undefined = $state();
  let generation = 0;

  let shownId = -1;
  $effect(() => {
    if (id !== shownId) {
      shownId = id;
      page = 0;
      search = '';
    }
    void $logsDeleted;
    if (!live && id > 0) void load(id, page);
  });

  async function load(runId: number, wanted: number) {
    const mine = ++generation;
    loading = true;
    await attempt('Could not load the log', async () => {
      const result = await getDeploymentLogs(runId, wanted * PAGE, PAGE);
      if (mine !== generation) return;
      stored = result.entries || [];
      total = result.total;
    });
    if (mine === generation) loading = false;
  }

  const lines = $derived(live ? $deployLogs : stored);
  const visible = $derived(
    search.trim()
      ? lines.filter((log) =>
          log.line.toLowerCase().includes(search.trim().toLowerCase())
        )
      : lines
  );

  $effect(() => {
    void visible;
    if (element && live && follow) element.scrollTop = element.scrollHeight;
  });

  async function clear() {
    const agreed = await ask({
      title: 'Delete the log of this run?',
      lines: ['The list of files and the backup are kept.'],
      action: 'Delete log',
      danger: true,
    });
    if (!agreed) return;
    await attempt('Could not delete the log', async () => {
      if (id > 0) await clearDeploymentLogs(id);
      if (($activeDeploymentId ?? -1) === id) $deployLogs = [];
      stored = [];
      total = 0;
      page = 0;
    });
  }
</script>

<div class="toolbar">
  <input
    class="input grow"
    data-find
    aria-label="Find in the log"
    placeholder={!live && total > PAGE
      ? 'Find on this page'
      : 'Find in the log'}
    bind:value={search}
  />
  {#if live}
    <label class="check"
      ><input type="checkbox" bind:checked={follow} /><span>Follow</span></label
    >
  {/if}
  <button
    type="button"
    class="btn"
    disabled={!visible.length}
    onclick={() => copyText(visible.map((log) => log.line).join('\n'), 'Log')}
    >Copy</button
  >
  <button
    type="button"
    class="btn"
    disabled={!lines.length || (live && $deployStatus === 'running')}
    onclick={clear}>Delete log…</button
  >
</div>
{#if visible.length}
  <!-- The log can be scrolled and copied with the keyboard. -->
  <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
  <div
    class="log"
    bind:this={element}
    tabindex="0"
    role="region"
    aria-label="Log"
  >
    {#each visible as log}<div class="log-line is-{log.stream}">
        {log.line}
      </div>{/each}
  </div>
  {#if !live}<Pager bind:page {total} size={PAGE} />{/if}
{:else}
  <div class="empty">
    {loading
      ? 'Loading…'
      : search.trim()
        ? 'No line matches.'
        : $deployStatus === 'running' && $activeDeploymentId === id
          ? 'Waiting for output…'
          : 'No log was stored for this run.'}
  </div>
{/if}
