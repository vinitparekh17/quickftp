<script lang="ts">
  import { runMenu } from '../actions';
  import { formatDateTime, resolveDeploymentStatus } from '../deploymentUtils';
  import { runsInScope, type HistoryScope } from '../selectionScope';
  import {
    activeDeployment,
    activeDeploymentId,
    deployStatus,
    rollingBackId,
  } from '../stores';
  import type { DeploymentDTO } from '../types';
  import {
    detailTab,
    focusPane,
    HISTORY_LIMIT,
    historyRuns,
    historyScope,
    reviewing,
    selectedConnection,
    selectedConnectionId,
    selectedProject,
    selectedProjectId,
    selectedRunId,
  } from '../workspace';
  import ListPane from './ListPane.svelte';
  import StatusText from './StatusText.svelte';

  let status = $state('');
  let search = $state('');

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
  /** A new attempt is not in the database until its build is done, but belongs on top. */
  const all = $derived([
    ...($activeDeployment &&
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
>
  {#snippet tools()}
    <select
      class="input small"
      aria-label="Show runs of"
      value={$historyScope}
      onchange={(event) =>
        ($historyScope = event.currentTarget.value as HistoryScope)}
    >
      <option value="project">{$selectedProject?.name ?? 'This project'}</option
      >
      <option value="pair">This project on this connection</option>
      <option value="connection"
        >{$selectedConnection?.name ?? 'This connection'}</option
      >
      <option value="all">All projects</option>
    </select>
  {/snippet}
  {#snippet toolbar()}
    <input
      class="input small grow"
      data-find
      aria-label="Find a run"
      placeholder="Find a run"
      bind:value={search}
    />
    <select class="input small" aria-label="Result" bind:value={status}>
      {#each FILTERS as [id, label]}<option value={id}>{label}</option>{/each}
    </select>
  {/snippet}
  {#snippet row(run)}
    <span class="column-status"><StatusText {run} /></span>
    <span class="hint column-id">{run.id ? `#${run.id}` : 'New'}</span>
    <span class="ellipsis grow" title={target(run)}>{target(run)}</span>
    <span class="hint nowrap" title={formatDateTime(run.startedAt)}
      >{when(run.startedAt)}</span
    >
  {/snippet}
  {#snippet empty()}
    {all.length ? 'No run matches.' : 'No deployments yet.'}
  {/snippet}
  {#snippet footer()}
    {#if all.length >= HISTORY_LIMIT}
      <p class="hint list-note">The newest {HISTORY_LIMIT} runs are shown.</p>
    {/if}
  {/snippet}
</ListPane>
