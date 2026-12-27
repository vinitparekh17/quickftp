<script lang="ts">
  import { closeRun, rollBack } from '../actions';
  import { deployStatus, pendingDeployments, rollingBackId } from '../stores';
  import { showRun } from '../workspace';
  import Icon from './Icon.svelte';

  const run = $derived($pendingDeployments[0]);
  const others = $derived($pendingDeployments.length - 1);
  const busy = $derived($deployStatus === 'running' || $rollingBackId !== null);
</script>

{#if run}
  <div class="recovery-bar" role="alert">
    <Icon name="warning" size={16} />
    <p>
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
    </p>
    <button type="button" class="btn" onclick={() => showRun(run)}
      >Details</button
    >
    <button
      type="button"
      class="btn"
      disabled={busy}
      onclick={() => closeRun(run)}>Close run…</button
    >
    {#if run.canRollBack}
      <button
        type="button"
        class="btn btn-danger"
        disabled={busy}
        onclick={() => rollBack(run)}
        >{$rollingBackId === run.id ? 'Rolling back…' : 'Roll back…'}</button
      >
    {/if}
  </div>
{/if}
