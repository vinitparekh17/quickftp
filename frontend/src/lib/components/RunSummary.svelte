<script lang="ts">
  import { closeRun, copyText, openBackup, review, rollBack } from '../actions';
  import {
    DEPLOYMENT_STAGES,
    formatBytes,
    formatDateTime,
    formatDuration,
    resolveDeploymentStatus,
    resolveStageState,
    skippedStages,
  } from '../deploymentUtils';
  import type { IconName } from '../icons';
  import { approvedText, commitText } from '../reviewList';
  import {
    activeDeploymentId,
    deployLogs,
    deployPhase,
    deployStatus,
    pendingDeployments,
    rollingBackId,
  } from '../stores';
  import type { DeploymentDTO } from '../types';
  import Icon from './Icon.svelte';

  let { run }: { run: DeploymentDTO } = $props();

  const running = $derived(
    $deployStatus === 'running' && $activeDeploymentId === run.id
  );
  const status = $derived(
    resolveDeploymentStatus(
      run,
      $activeDeploymentId,
      $deployStatus === 'running',
      $rollingBackId
    )
  );
  const interrupted = $derived(
    $pendingDeployments.some((item) => item.id === run.id)
  );
  const busy = $derived($deployStatus === 'running' || $rollingBackId !== null);
  const phase = $derived(running ? $deployPhase : run.currentPhase);
  const stages = $derived(
    DEPLOYMENT_STAGES.map((stage) => ({
      ...stage,
      state: resolveStageState(
        stage.key,
        phase,
        status.key,
        false,
        skippedStages(run)
      ),
    })).filter((stage) => stage.state !== 'skipped')
  );
  const problem = $derived(
    status.key === 'rollback_failed' || status.key === 'interrupted'
      ? status.desc
      : status.key === 'rolled_back'
        ? ''
        : status.key === 'cancelled' &&
            /context canceled$/.test(run.errorMessage)
          ? 'You cancelled this deployment.'
          : run.errorMessage
  );

  const STATES: Record<string, { icon: IconName; label: string }> = {
    completed: { icon: 'success', label: 'Done' },
    running: { icon: 'loader', label: 'Running' },
    failed: { icon: 'error', label: 'Stopped here' },
    cancelled: { icon: 'warning', label: 'Cancelled here' },
    pending: { icon: 'clock', label: 'Not started' },
  };

  /** Build tools can print anything, so their output is not read as progress. */
  const progress = $derived.by(() => {
    if (!running || $deployPhase === 'build') return null;
    for (let i = $deployLogs.length - 1; i >= 0; i--) {
      const match =
        /(Uploading|Upload verified|Backup verified) (.+) \((\d+)\/(\d+), (?:(\d+)\/)?(\d+) bytes\)$/.exec(
          $deployLogs[i].line
        );
      if (match)
        return {
          text: `${match[1] === 'Backup verified' ? 'Copied' : match[1] === 'Uploading' ? 'Uploading' : 'Checked'} ${match[2]}`,
          done: Number(match[3]) - (match[1] === 'Uploading' ? 1 : 0),
          total: Number(match[4]),
          bytes: match[5]
            ? `, ${formatBytes(Number(match[5]))} of ${formatBytes(Number(match[6]))}`
            : '',
        };
    }
    return null;
  });

  let now = $state(Date.now());
  $effect(() => {
    if (!running) return;
    const timer = setInterval(() => (now = Date.now()), 1000);
    return () => clearInterval(timer);
  });
</script>

<div class="scroll">
  {#if !running}
    <div class="run-actions">
      <button
        type="button"
        class="btn"
        disabled={busy}
        onclick={() => review(run.projectId, run.connectionId)}
        >Deploy again…</button
      >
      {#if interrupted}
        <button
          type="button"
          class="btn"
          disabled={busy}
          onclick={() => closeRun(run)}>Close run…</button
        >
      {/if}
      {#if run.canRollBack}
        <button
          type="button"
          class="btn btn-danger"
          disabled={busy}
          onclick={() => rollBack(run)}
          ><Icon name="rollback" size={14} />{$rollingBackId === run.id
            ? 'Rolling back…'
            : 'Roll back…'}</button
        >
      {/if}
    </div>
  {/if}

  {#if problem || (run.rollbackBlocked && !['completed', 'rolled_back', 'running'].includes(status.key))}
    <div
      class="notice {status.key === 'cancelled' || status.key === 'interrupted'
        ? 'notice-warning'
        : 'notice-error'}"
    >
      {#if problem}<p class="selectable">{problem}</p>{/if}
      {#if status.key === 'rollback_failed' && run.errorMessage}
        <p>The deployment itself had stopped with: {run.errorMessage}</p>
      {/if}
      {#if run.canRollBack}
        <p>
          You can roll back to the files from before this run. Every backup file
          is checked before the server is changed.
        </p>
      {:else if run.rollbackBlocked}
        <p>Rollback is not available: {run.rollbackBlocked}.</p>
      {/if}
    </div>
  {/if}

  {#if progress}
    <div class="progress">
      <progress
        max={progress.total}
        value={progress.done}
        aria-label="Files done"
      ></progress>
      <span>{progress.done} of {progress.total} files{progress.bytes}</span>
      <span class="mono ellipsis" title={progress.text}>{progress.text}</span>
    </div>
  {/if}

  <div class="summary-columns">
    <dl class="facts">
      <dt>Project</dt>
      <dd>{run.projectName || `Project #${run.projectId}`}</dd>
      <dt>Server</dt>
      <dd class="selectable">
        {run.connectionHost}{run.connectionPort
          ? `:${run.connectionPort}`
          : ''}, folder {run.remoteRoot || '/'}
        {#if run.id > 0 && !running && !run.targetRecorded}
          <span class="hint"
            >The connection as it is now. This run did not record its server.</span
          >
        {/if}
      </dd>
      <dt>Connection</dt>
      <dd>{run.connectionName || `Connection #${run.connectionId}`}</dd>
      <dt>Started</dt>
      <dd>{formatDateTime(run.startedAt)}</dd>
      <dt>{running ? 'Running for' : 'Duration'}</dt>
      <dd>
        {running
          ? formatDuration(run.startedAt, new Date(now).toISOString())
          : run.finishedAt
            ? formatDuration(run.startedAt, run.finishedAt)
            : 'Unknown'}
      </dd>
      <dt>Build</dt>
      <dd class="mono selectable">
        {run.buildCommand || 'No build command'}, output {run.outputRelPath ||
          '.'}
      </dd>
      {#if run.commit?.hash}
        <dt>Commit</dt>
        <dd class="selectable" title={run.commit.hash}>
          {commitText(run.commit)}
          {#if run.commit.subject}<span class="hint">{run.commit.subject}</span
            >{/if}
        </dd>
      {/if}
      {#if run.reviewed}
        <dt>Approved</dt>
        <dd>{approvedText(run.reviewed)}</dd>
      {/if}
      {#if run.exceptions}
        <dt>Exception</dt>
        <dd class="selectable">
          {#each run.exceptions.split('\n') as line}<p>{line}</p>{/each}
        </dd>
      {/if}
      <dt>Backup</dt>
      <dd>
        {#if run.backupDir}
          <span class="mono selectable break">{run.backupDir}</span>
          <span class="inline-actions">
            <button type="button" class="link" onclick={() => openBackup(run)}
              >Open folder</button
            >
            <button
              type="button"
              class="link"
              onclick={() => copyText(run.backupDir, 'Backup folder')}
              >Copy path</button
            >
          </span>
          {#if run.backupMode === 'without_excluded'}<span class="hint"
              >Without the files this project never publishes; this run did not
              change them.</span
            >{/if}
        {:else}
          {running ? 'Not made yet' : 'None'}
        {/if}
      </dd>
    </dl>

    <ol class="stages" aria-label="Steps">
      {#each stages as stage (stage.key)}
        <li class="stage is-{stage.state}" title={stage.description}>
          <Icon
            name={STATES[stage.state].icon}
            size={14}
            spin={stage.state === 'running'}
          /><span>{stage.label}</span><span class="stage-state"
            >{STATES[stage.state].label}</span
          >
        </li>
      {/each}
    </ol>
  </div>
</div>
