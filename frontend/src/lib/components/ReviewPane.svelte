<script lang="ts">
  import { tick } from 'svelte';
  import { closeReview, editConnection, editProject } from '../actions';
  import {
    DEPLOYMENT_STAGES,
    formatBytes,
    formatDateTime,
    resolveStageState,
  } from '../deploymentUtils';
  import { backupText, commitText, groupFiles } from '../reviewList';
  import { environmentLabel, securityLabel } from '../selectionScope';
  import {
    activeDeployment,
    addToast,
    deployLogs,
    deployPhase,
    deployStatus,
    prepared,
    preparing,
  } from '../stores';
  import type { ApprovalDTO } from '../types';
  import { prepareDeploy, startDeploy } from '../wailsjs';
  import { selectedConnection, selectedProject } from '../workspace';
  import Icon from './Icon.svelte';
  import ProductionRules from './ProductionRules.svelte';
  import ReviewFiles from './ReviewFiles.svelte';

  let backupMode = $state<ApprovalDTO['backupMode']>('without_excluded');
  let deleteExtra = $state(false);
  let offline = $state(false);
  let offlineSeconds = $state(1.5);
  let offlinePage = $state(
    '<!DOCTYPE html><html><head><title>Maintenance</title></head><body><h1>Maintenance in progress</h1><p>The application is being updated. Please try again shortly.</p></body></html>'
  );
  let confirmedName = $state('');
  let blocked = $state(false);
  let busy = $state(false);
  let error = $state('');

  const project = $derived($selectedProject);
  const connection = $derived($selectedConnection);
  const folder = $derived(connection?.remoteRoot || '/');
  const isThis = (item: { projectId: number; connectionId: number } | null) =>
    item?.projectId === project?.id && item?.connectionId === connection?.id;
  const plan = $derived(isThis($prepared) ? $prepared : null);
  const building = $derived($preparing && isThis($activeDeployment));
  /** A preparation that could not even start has no run that explains it. */
  const problem = $derived(
    error ||
      ($activeDeployment?.status === 'failed' &&
      !$activeDeployment.id &&
      isThis($activeDeployment)
        ? $activeDeployment.errorMessage
        : '')
  );

  const deletes = $derived(deleteExtra && backupMode !== 'none');
  const groups = $derived(groupFiles(plan?.files ?? [], deletes));
  const production = $derived(connection?.environment === 'prod');
  const named = $derived(
    !production ||
      confirmedName.trim().toLowerCase() ===
        connection?.name.trim().toLowerCase()
  );
  const ready = $derived(
    !!plan && named && !blocked && !busy && $deployStatus !== 'running'
  );
  const steps = $derived(
    DEPLOYMENT_STAGES.slice(0, 3).map((stage) => ({
      ...stage,
      state: resolveStageState(stage.key, $deployPhase, 'running'),
    }))
  );

  // Another server needs its own decision about deleting files, and every list
  // needs its own confirmation.
  $effect(() => {
    void connection?.id;
    void project?.id;
    deleteExtra = false;
    backupMode = 'without_excluded';
  });
  $effect(() => {
    void plan?.id;
    void connection?.id;
    confirmedName = '';
    error = '';
  });

  async function prepare() {
    if (!project || !connection || busy || $deployStatus === 'running') return;
    busy = true;
    error = '';
    try {
      await prepareDeploy(project.name, connection.name);
    } catch (cause: any) {
      error = cause?.message || String(cause);
    }
    busy = false;
  }

  async function start(event: SubmitEvent) {
    event.preventDefault();
    if (!plan || !project || !ready) return;
    busy = true;
    error = '';
    try {
      await startDeploy(plan.id, {
        backupMode,
        deleteExtra: deletes,
        deletes: groups.deleted.length,
        confirmedName,
        iisOfflinePage:
          project.projectType === 'dotnet' && offline ? offlinePage : '',
        iisShutdownDelay: Math.round((Number(offlineSeconds) || 1.5) * 1000),
      });
    } catch (cause: any) {
      error = cause?.message || String(cause);
      addToast('error', `Not started: ${error}`, 8000);
      await tick();
      top?.scrollIntoView();
    }
    busy = false;
  }
  let top: HTMLElement | undefined = $state();
</script>

{#snippet target()}
  {#if project && connection}
    <dl class="facts">
      <dt>From</dt>
      <dd>
        <strong>{project.name}</strong><br /><span class="mono"
          >{project.localPath}</span
        >
      </dd>
      <dt>To</dt>
      <dd>
        <strong>{connection.host}:{connection.port}</strong>, folder
        <strong class="mono">{folder}</strong><br />{connection.name},
        {environmentLabel(connection.environment)}, {securityLabel(connection)}
      </dd>
      <dt>Build</dt>
      <dd>
        <span class="mono">{project.buildCommand || 'No build command'}</span>,
        output <span class="mono">{project.outputRelPath}</span>
      </dd>
    </dl>
  {/if}
{/snippet}

{#snippet protection()}
  {#if connection}
    {#if !connection.environment}
      <p class="notice notice-warning">
        This connection has no environment, so it may be a production server
        without the protection for production.
        <button
          type="button"
          class="link"
          onclick={() => editConnection(connection.id)}>Set it…</button
        >
      </p>
    {/if}
    <ProductionRules
      {connection}
      withoutBackup={!!plan && backupMode === 'none'}
      bind:blocked
    />
  {/if}
{/snippet}

{#if !project || !connection}
  <div class="empty">Select a project and a connection.</div>
{:else if building}
  <div class="scroll review">
    {@render target()}
    <ol class="stages short" aria-label="Steps">
      {#each steps as step (step.key)}
        <li class="stage is-{step.state}">
          <Icon
            name={step.state === 'completed'
              ? 'success'
              : step.state === 'running'
                ? 'loader'
                : 'clock'}
            size={14}
            spin={step.state === 'running'}
          /><span>{step.label}</span>
        </li>
      {/each}
    </ol>
    <div class="log tail" aria-label="Last output">
      {#each $deployLogs.slice(-12) as log}<div
          class="log-line is-{log.stream}"
        >
          {log.line}
        </div>{:else}Waiting for output…{/each}
    </div>
  </div>
  <footer class="pane-footer">
    <span class="hint"
      >The server is only read. The list of files appears when this is done.</span
    >
  </footer>
{:else if !plan}
  <div class="scroll review">
    {#if problem}<p class="notice notice-error selectable">{problem}</p>{/if}
    {@render target()}
    {@render protection()}
    <p>
      Prepare builds the project on this PC, reads the server and lists every
      file that would be added, replaced, deleted or kept. You decide after
      that.
    </p>
  </div>
  <footer class="pane-footer">
    <span class="hint">Nothing is changed on the server.</span>
    <button type="button" class="btn" onclick={closeReview}>Cancel</button>
    <button
      type="button"
      class="btn btn-primary"
      data-focus
      disabled={busy || $deployStatus === 'running'}
      onclick={prepare}>Prepare</button
    >
  </footer>
{:else}
  <div class="scroll review">
    <p class="built" bind:this={top}>
      <span
        >Built {formatDateTime(plan.preparedAt)}{plan.commit.hash
          ? ' from commit '
          : ''}{#if plan.commit.hash}<strong
            class="selectable"
            title="{plan.commit.hash}: {plan.commit.subject}"
            >{commitText(plan.commit)}</strong
          >{/if}</span
      >
      <button type="button" class="link" disabled={busy} onclick={prepare}
        >Prepare again</button
      >
      {#if !plan.commit.hash}
        <span class="hint"
          >No commit is recorded: {plan.commitNote || 'none was found'}.</span
        >
      {/if}
    </p>
    {#if error}<p class="notice notice-error selectable">{error}</p>{/if}
    {#if plan.changes.length}
      <div class="notice notice-warning" role="alert">
        <p>
          <strong>The server changed after your review.</strong> Nothing was written.
          This is the new list:
        </p>
        <p class="mono selectable">
          {plan.changes.slice(0, 8).join(', ')}{plan.changes.length > 8
            ? ` and ${plan.changes.length - 8} more`
            : ''}
        </p>
      </div>
    {/if}
    {@render protection()}

    <div class="choices-row">
      <label class="field"
        ><span>Type of deployment</span><select
          class="input"
          data-focus
          bind:value={backupMode}
        >
          <option value="without_excluded">Subsequent (usual)</option>
          <option value="all">Full, with a backup of everything</option>
          <option value="none">No backup</option>
        </select></label
      >
      <label class="check"
        ><input
          type="checkbox"
          bind:checked={deleteExtra}
          disabled={backupMode === 'none'}
        /><span>Delete server files that are not in this build</span></label
      >
    </div>
    {#if backupMode !== 'none'}
      <p class="hint">{backupText(plan.files, backupMode, formatBytes)}</p>
    {/if}
    {#if backupMode === 'none' && !production}
      <p class="notice notice-warning">
        Without a backup this deployment cannot be rolled back.
      </p>
    {:else if groups.deleted.length}
      <p class="notice notice-error">
        {groups.deleted.length === 1
          ? 'One file is deleted'
          : `${groups.deleted.length} files are deleted`} from {folder}. Check
        the list, it can contain uploads. Files that your rules protect are
        marked.
        <button
          type="button"
          class="link"
          onclick={() => editProject(project.id)}>Change rules…</button
        >
      </p>
    {/if}

    {#if project.projectType === 'dotnet'}
      <label class="check"
        ><input type="checkbox" bind:checked={offline} /><span
          >Take the site offline while files are replaced (IIS, app_offline.htm)</span
        ></label
      >
      {#if offline}
        <div class="indented">
          <label class="field short"
            ><span>Wait before replacing files, in seconds</span><input
              class="input"
              type="number"
              min="0.5"
              step="0.5"
              bind:value={offlineSeconds}
            /></label
          >
          <label class="field"
            ><span>Page shown to visitors</span><textarea
              class="input mono"
              rows="3"
              bind:value={offlinePage}
            ></textarea></label
          >
        </div>
      {/if}
    {/if}

    {#key plan.id}<ReviewFiles {groups} />{/key}

    <details>
      <summary>What happens when you start</summary>
      <ol>
        <li>
          The build and the server are compared with this list again. If
          anything on it is different, nothing is written.
        </li>
        <li>
          {backupMode === 'none'
            ? 'No backup is made.'
            : backupMode === 'all'
              ? 'All server files are copied to the backup folder on this PC.'
              : 'Server files are copied to the backup folder on this PC, except those this project never publishes.'}
        </li>
        <li>
          Files that differ are uploaded under temporary names, read back and
          compared. The site does not change until all of them are there.{backupMode ===
          'none'
            ? ' Without a backup, every file of the build is sent.'
            : ''}
        </li>
        <li>
          Each old file is deleted and the new one renamed, so a file is missing
          for a moment while it is replaced. Pages (.html) come last.
        </li>
      </ol>
    </details>
  </div>
  <form class="pane-footer" onsubmit={start}>
    {#if production}
      <label class="confirm"
        ><span>Type <strong>{connection.name}</strong> to publish</span><input
          class="input"
          autocomplete="off"
          spellcheck="false"
          disabled={blocked}
          bind:value={confirmedName}
        /></label
      >
    {:else}
      <span class="hint">Nothing has been changed on the server yet.</span>
    {/if}
    <button type="button" class="btn" disabled={busy} onclick={closeReview}
      >Cancel</button
    >
    <button type="submit" class="btn btn-primary" disabled={!ready}
      >Start deployment</button
    >
  </form>
{/if}
