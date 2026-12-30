<script lang="ts">
  import { tick } from 'svelte';
  import { runMenu } from '../actions';
  import { formatDateTime, resolveDeploymentStatus } from '../deploymentUtils';
  import {
    environmentShort,
    runsInScope,
    type HistoryScope,
  } from '../selectionScope';
  import {
    activeDeployment,
    activeDeploymentId,
    connections,
    deployStatus,
    preparing,
    rollingBackId,
  } from '../stores';
  import type { DeploymentDTO } from '../types';
  import {
    detailTab,
    filteringHistory,
    focusPane,
    HISTORY_LIMIT,
    historyRuns,
    historyScope,
    loadingWorkspace,
    reviewing,
    selectedConnectionId,
    selectedProjectId,
    selectedRunId,
  } from '../workspace';
  import Icon from './Icon.svelte';
  import ListPane from './ListPane.svelte';
  import StatusText from './StatusText.svelte';

  let status = $state('');
  let search = $state('');
  let field: HTMLInputElement | undefined = $state();

  const FILTERS: [string, string, string[]][] = [
    ['', 'Any result', []],
    ['completed', 'Success', ['completed']],
    ['failed', 'Failed', ['failed', 'rollback_failed']],
    ['cancelled', 'Cancelled', ['cancelled']],
    ['interrupted', 'Interrupted', ['interrupted']],
    ['rolled_back', 'Rolled back', ['rolled_back', 'rolling_back']],
    ['running', 'Running', ['running']],
  ];

  const statusOf = (run: DeploymentDTO) =>
    resolveDeploymentStatus(
      run,
      $activeDeploymentId,
      $deployStatus === 'running',
      $rollingBackId
    );
  /** A run that was just started is not in the database yet, but belongs on top. */
  const all = $derived([
    ...($activeDeployment &&
    ($activeDeployment.id > 0 ||
      ($deployStatus === 'running' && !$preparing)) &&
    !$historyRuns.some((run) => run.id === $activeDeployment?.id)
      ? runsInScope(
          [$activeDeployment],
          $historyScope,
          $selectedProjectId,
          $selectedConnectionId
        )
      : []),
    ...$historyRuns,
  ]);
  const rows = $derived(
    all.filter((run) => {
      const keys = FILTERS.find(([id]) => id === status)![2];
      return (
        (!keys.length || keys.includes(statusOf(run).key)) &&
        `#${run.id} ${run.projectName} ${run.connectionName} ${run.connectionHost} ${statusOf(run).label}`
          .toLowerCase()
          .includes(search.trim().toLowerCase())
      );
    })
  );
  const selectedId = $derived(
    $selectedRunId === 0 ? $activeDeploymentId : $selectedRunId
  );
  const target = (run: DeploymentDTO) =>
    $historyScope === 'project'
      ? run.connectionName
      : $historyScope === 'connection'
        ? run.projectName
        : `${run.projectName} › ${run.connectionName}`;
  const environment = (run: DeploymentDTO) =>
    $connections.find((item) => item.id === run.connectionId)?.environment;

  // A hidden filter must not hide runs.
  function toggleFilter() {
    status = search = '';
    $filteringHistory = !$filteringHistory;
  }
  const when = (iso: string) => {
    const date = new Date(iso);
    return date.toDateString() === new Date().toDateString()
      ? date.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })
      : date.toLocaleDateString([], {
          day: 'numeric',
          month: 'short',
          year:
            date.getFullYear() === new Date().getFullYear()
              ? undefined
              : 'numeric',
        });
  };

  function select(run: DeploymentDTO) {
    $selectedRunId = run.id === $activeDeploymentId ? 0 : run.id;
    if (!$reviewing && $detailTab === 'server') $detailTab = 'summary';
  }
</script>

{#snippet filter()}
  <input
    class="input small grow"
    data-find
    bind:this={field}
    onkeydown={(event) => {
      if (event.key !== 'Escape') return;
      toggleFilter();
      focusPane('history');
    }}
    aria-label="Find a run"
    placeholder="Find a run"
    bind:value={search}
  />
  <select class="input small" aria-label="Result" bind:value={status}>
    {#each FILTERS as [id, label]}<option value={id}>{label}</option>{/each}
  </select>
{/snippet}

<ListPane
  pane="history"
  title="History"
  {rows}
  {selectedId}
  describe={(run) =>
    `${run.id ? `Run ${run.id}` : 'New run'}, ${statusOf(run).label}, ${run.projectName} to ${run.connectionName}, ${formatDateTime(run.startedAt)}`}
  onselect={select}
  onopen={(run) => {
    select(run);
    $reviewing = false;
    focusPane('detail');
  }}
  menu={runMenu}
  toolbar={$filteringHistory ? filter : undefined}
>
  {#snippet tools()}
    <select
      class="input small quiet"
      aria-label="Show runs of"
      value={$historyScope}
      onchange={(event) =>
        ($historyScope = event.currentTarget.value as HistoryScope)}
    >
      <option value="project">This project</option>
      <option value="pair">This project to this server</option>
      <option value="connection">All projects to this server</option>
      <option value="all">All projects</option>
    </select>
    <button
      type="button"
      class="icon-button"
      aria-label={$filteringHistory ? 'Close the filter' : 'Find a run'}
      aria-pressed={$filteringHistory}
      title="{$filteringHistory ? 'Close the filter' : 'Find a run'} (Ctrl+F)"
      onclick={() => {
        toggleFilter();
        if ($filteringHistory) void tick().then(() => field?.focus());
      }}
      ><Icon name={$filteringHistory ? 'close' : 'search'} size={14} /></button
    >
  {/snippet}
  {#snippet row(run)}
    <span class="run-line">
      <StatusText {run} />
      <span class="hint">{run.id ? `#${run.id}` : 'New'}</span>
      <span class="hint push-left" title={formatDateTime(run.startedAt)}
        >{when(run.startedAt)}</span
      >
    </span>
    <span class="run-line">
      <span class="ellipsis grow" title={target(run)}>{target(run)}</span>
      {#if environmentShort(environment(run))}<span
          class="environment is-{environment(run)}"
          >{environmentShort(environment(run))}</span
        >{/if}
    </span>
  {/snippet}
  {#snippet empty()}
    {#if !$loadingWorkspace}
      {all.length
        ? 'No run matches.'
        : 'No deployments yet. The history is kept on this PC only.'}
    {/if}
  {/snippet}
  {#snippet footer()}
    {#if all.length >= HISTORY_LIMIT}
      <p class="hint list-note">The newest {HISTORY_LIMIT} runs are shown.</p>
    {/if}
  {/snippet}
</ListPane>
