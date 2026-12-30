<script lang="ts">
  import { pageItems } from '../activityGroups';
  import {
    formatBytes,
    formatChecksum,
    latestStates,
  } from '../deploymentUtils';
  import type { DeploymentDTO, DeploymentFileDTO } from '../types';
  import { getDeploymentFiles } from '../wailsjs';
  import Icon from './Icon.svelte';
  import Pager from './Pager.svelte';

  let { run }: { run: DeploymentDTO } = $props();

  let files: DeploymentFileDTO[] = $state.raw([]);
  let loading = $state(false);
  let error = $state('');
  let stage = $state('');
  let search = $state('');
  let page = $state(0);

  // Loads again when the run ends, because its journal has grown until then.
  let generation = 0;
  const id = $derived(run.id);
  const key = $derived(`${run.id}:${run.status}:${run.rollbackStatus}`);
  $effect(() => {
    void key;
    void load(id);
  });

  async function load(runId: number) {
    const mine = ++generation;
    if (runId === 0) return void (files = []);
    loading = true;
    error = '';
    try {
      const result = await getDeploymentFiles(runId, '');
      if (mine === generation) files = latestStates(result || []);
    } catch (cause: any) {
      if (mine === generation) {
        files = [];
        error = cause?.message || String(cause);
      }
    } finally {
      if (mine === generation) loading = false;
    }
  }

  const STAGES = [
    ['upload', 'Uploaded'],
    ['backup', 'Backed up'],
    ['delete', 'Deleted'],
  ];
  const count = (name: string) =>
    files.filter((file) => file.stage === name).length;
  const visible = $derived(
    files.filter(
      (file) =>
        (!stage || file.stage === stage) &&
        `${file.relativePath} ${file.status} ${file.errorDetail} ${file.sha256Local}`
          .toLowerCase()
          .includes(search.trim().toLowerCase())
    )
  );
  $effect(() => {
    void stage;
    void search;
    void id;
    page = 0;
  });

  function outcome(file: DeploymentFileDTO): string {
    if (file.status === 'verified')
      return file.stage === 'backup'
        ? 'Copied, SHA-256 recorded'
        : 'SHA-256 matched';
    if (file.status === 'completed')
      return file.stage === 'delete' ? 'Deleted' : 'Done';
    return file.status.charAt(0).toUpperCase() + file.status.slice(1);
  }
  const NAMES: Record<string, string> = {
    upload: 'Upload',
    backup: 'Backup',
    delete: 'Delete',
  };
</script>

<div class="toolbar">
  <select class="input" aria-label="Show" bind:value={stage}>
    <option value="">All ({files.length})</option>
    {#each STAGES as [name, label]}<option value={name}
        >{label} ({count(name)})</option
      >{/each}
  </select>
  <input
    class="input grow"
    data-find
    aria-label="Find a file"
    placeholder="Find path, result or SHA-256"
    bind:value={search}
  />
  <button type="button" class="btn" disabled={loading} onclick={() => load(id)}
    >{loading ? 'Loading…' : 'Reload'}</button
  >
</div>
{#if error}
  <p class="notice notice-error">Could not load the files: {error}</p>
{:else if visible.length}
  <div class="scroll table-scroll">
    <table class="grid">
      <thead
        ><tr
          ><th>Step</th><th>File</th><th class="number">Size</th><th>Result</th
          ><th>SHA-256</th></tr
        ></thead
      >
      <tbody>
        {#each pageItems(visible, page) as file (file.id)}
          <tr>
            <td>{NAMES[file.stage] ?? file.stage}</td>
            <td class="mono selectable break">{file.relativePath}</td>
            <td class="number">{formatBytes(file.sizeBytes)}</td>
            <td
              class={{
                'is-danger': file.status === 'failed',
                'is-success': file.status === 'verified',
              }}
              ><Icon
                name={file.status === 'failed'
                  ? 'error'
                  : ['verified', 'completed'].includes(file.status)
                    ? 'check'
                    : 'clock'}
                size={12}
              />
              {outcome(file)}{#if file.errorDetail}<br /><span
                  class="selectable">{file.errorDetail}</span
                >{/if}</td
            >
            <td class="mono selectable" title={file.sha256Local}
              >{formatChecksum(file.sha256Local)}</td
            >
          </tr>
        {/each}
      </tbody>
    </table>
  </div>
  <Pager bind:page total={visible.length} />
{:else}
  <div class="empty">
    {loading
      ? 'Loading…'
      : files.length
        ? 'No file matches.'
        : 'No file was copied or changed in this run.'}
  </div>
{/if}
