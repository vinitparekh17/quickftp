<script lang="ts">
  import Icon from './Icon.svelte';
  import {
    deploymentHistory,
    pendingDeployments,
    currentPage,
    deployStatus,
    deploymentProjectId,
    requestedDeploymentId,
    addToast,
  } from '../stores';
  import { closeRunQuestion, rollbackQuestion } from '../deploymentUtils';
  import {
    closeInterruptedDeployment,
    getDeployment,
    getPendingDeployments,
    rollbackDeployment,
  } from '../wailsjs';

  let busy = false;
  let rollingBack = false;

  $: run = $pendingDeployments[0];
  $: others = $pendingDeployments.length - 1;

  // Other screens reload the history after a rollback, which may settle this run.
  $: void refresh($deploymentHistory);

  async function refresh(_changed?: unknown) {
    try {
      $pendingDeployments = await getPendingDeployments();
    } catch (err: any) {
      addToast(
        'error',
        `Could not check for interrupted deployments: ${err.message}`
      );
    }
  }

  async function settle(id: number, action: () => Promise<void>, done: string) {
    busy = true;
    try {
      await action();
      addToast('success', done);
    } catch (err: any) {
      addToast('error', err.message, 12000);
    } finally {
      const updated = await getDeployment(id).catch(() => null);
      if (updated)
        $deploymentHistory = $deploymentHistory.map((d) =>
          d.id === id ? updated : d
        );
      await refresh();
      busy = rollingBack = false;
    }
  }

  function rollBack() {
    const { id, connectionHost } = run;
    if (!confirm(rollbackQuestion(run))) return;
    rollingBack = true;
    void settle(
      id,
      () => rollbackDeployment(id, connectionHost ?? ''),
      `Deployment #${id} rolled back`
    );
  }

  function close() {
    const { id } = run;
    if (!confirm(closeRunQuestion(run))) return;
    void settle(
      id,
      () => closeInterruptedDeployment(id),
      `Deployment #${id} closed`
    );
  }

  function view() {
    $deploymentProjectId = run.projectId;
    $requestedDeploymentId = run.id;
    $currentPage = 'history';
  }
</script>

{#if run}
  <div class="recovery-banner" role="alert">
    <div class="recovery-banner-text">
      <Icon name="warning" size={18} />
      <div>
        <strong
          >Deployment #{run.id} of {run.projectName} to {run.connectionHost} was interrupted.</strong
        >
        {#if !run.changedServer}
          It changed nothing on the server.
        {:else}
          The server may hold a mix of old and new files.
          {#if run.rollbackStatus === 'failed'}
            The last rollback failed: {run.rollbackError}
          {/if}
          {#if !run.canRollBack}
            Rollback is not available: {run.rollbackBlocked}.
          {/if}
        {/if}
        {#if others > 0}({others} more){/if}
      </div>
    </div>
    <div class="recovery-banner-actions">
      <button class="btn btn-secondary btn-sm" on:click={view} disabled={busy}>
        <Icon name="history" size={14} />
        Details
      </button>
      <button
        class="btn btn-secondary btn-sm"
        on:click={close}
        disabled={busy || $deployStatus === 'running'}
      >
        {run.changedServer ? 'Close without rollback' : 'Close'}
      </button>
      {#if run.canRollBack}
        <button
          class="btn btn-danger btn-sm"
          on:click={rollBack}
          disabled={busy || $deployStatus === 'running'}
        >
          <Icon name="rollback" size={14} spin={rollingBack} />
          {rollingBack ? 'Rolling back...' : 'Roll back'}
        </button>
      {/if}
    </div>
  </div>
{/if}

<style>
  .recovery-banner-actions {
    display: flex;
    flex-shrink: 0;
    gap: 8px;
  }
</style>
