<script lang="ts" module>
  /** The folder last opened on each connection. */
  const lastFolder = new Map<number, string>();
  /** The last listing of each folder. It is shown until the server has answered. */
  const listings = new Map<string, RemoteFileDTO[]>();
</script>

<script lang="ts">
  import { onDestroy, onMount, untrack } from 'svelte';
  import { attempt } from '../actions';
  import { formatBytes } from '../deploymentUtils';
  import { getFileIcon } from '../icons';
  import { keyboardSelection, pointerSelection } from '../selection';
  import { press } from '../press';
  import { addToast } from '../stores';
  import type { ConnectionDTO, RemoteFileDTO } from '../types';
  import {
    deleteRemoteEntries,
    downloadSelection,
    listRemoteDirectory,
    queueUpload,
    queueUploadDirectory,
    selectDirectory,
    selectFiles,
  } from '../wailsjs';
  import { ask, showDock, type MenuItem } from '../workspace';
  import { openMenu } from './ContextMenu.svelte';
  import Icon from './Icon.svelte';

  /** The parent creates this again for another connection. */
  let { connection }: { connection: ConnectionDTO } = $props();

  const tidy = (folder: string) => folder.trim().replace(/\/+$/, '') || '/';
  const root = $derived(tidy(connection.remoteRoot || '/'));
  let folder = $state(
    untrack(() => lastFolder.get(connection.id) ?? tidy(connection.remoteRoot))
  );
  let typed = $state(untrack(() => folder));
  let entries: RemoteFileDTO[] = $state.raw([]);
  let loading = $state(false);
  /** True if the rows are the current folder, from now or from the last visit. */
  let known = $state(false);
  let error = $state('');
  let busy = $state(false);
  let search = $state('');
  let selected: string[] = $state.raw([]);
  let anchor = -1;
  let focused = $state(-1);
  let back: string[] = $state.raw([]);
  let forward: string[] = $state.raw([]);
  let list: HTMLDivElement | undefined = $state();

  const nameOf = (path: string) => path.split('/').pop() || path;
  const inFolder = (name: string) => `${folder === '/' ? '' : folder}/${name}`;
  const visible = $derived(
    entries
      .filter((entry) =>
        nameOf(entry.path).toLowerCase().includes(search.trim().toLowerCase())
      )
      .sort(
        (a, b) =>
          Number(b.isDir) - Number(a.isDir) || a.path.localeCompare(b.path)
      )
  );
  // Never act on a file that the filter hides.
  const chosen = $derived(
    visible.filter((entry) => selected.includes(entry.path))
  );

  // An earlier listing may be out of date, so nothing is done with it.
  const ready = $derived(chosen.length > 0 && !busy && !loading);

  let generation = 0;
  onMount(() => void load(0));
  onDestroy(() => generation++);

  async function load(wait = 120) {
    const mine = ++generation;
    const key = [
      connection.host,
      connection.username,
      connection.id,
      folder,
    ].join('\n');
    const last = listings.get(key);
    known = !!last;
    entries = last ?? [];
    loading = true;
    error = '';
    selected = [];
    anchor = focused = -1;
    // Quick steps through folders become one request to the server.
    if (wait) await new Promise((resolve) => setTimeout(resolve, wait));
    if (mine !== generation) return;
    try {
      const result = await listRemoteDirectory(connection.id, folder);
      listings.set(key, result || []);
      if (mine === generation) {
        entries = result || [];
        known = true;
      }
    } catch (cause: any) {
      listings.delete(key);
      if (mine !== generation) return;
      entries = [];
      error = cause?.message || String(cause);
    } finally {
      if (mine === generation) loading = false;
    }
  }

  function go(next: string) {
    folder = tidy(next);
    typed = folder;
    search = '';
    lastFolder.set(connection.id, folder);
    void load();
  }
  function open(path: string) {
    if (tidy(path) === folder) return void load(0);
    back = [...back, folder];
    forward = [];
    go(path);
  }
  function goBack() {
    const previous = back.at(-1);
    if (previous === undefined) return;
    back = back.slice(0, -1);
    forward = [folder, ...forward];
    go(previous);
  }
  function goForward() {
    const next = forward[0];
    if (next === undefined) return;
    forward = forward.slice(1);
    back = [...back, folder];
    go(next);
  }
  function up() {
    if (folder === root || folder === '/') return;
    open(folder.split('/').slice(0, -1).join('/') || '/');
  }

  function choose(index: number, event: MouseEvent) {
    const next = pointerSelection(visible, selected, anchor, index, event);
    selected = next.selected;
    anchor = next.anchor;
    focused = index;
    list?.focus();
  }

  function keydown(event: KeyboardEvent) {
    if (event.altKey && event.key === 'ArrowLeft') return goBack();
    if (event.altKey && event.key === 'ArrowRight') return goForward();
    if (
      event.key === 'Backspace' ||
      (event.altKey && event.key === 'ArrowUp')
    ) {
      event.preventDefault();
      return up();
    }
    if (!visible.length) return;
    const target = {
      ArrowDown: focused + 1,
      ArrowUp: focused - 1,
      PageDown: focused + 10,
      PageUp: focused - 10,
      Home: 0,
      End: visible.length - 1,
    }[event.key];
    if (target !== undefined) {
      event.preventDefault();
      focused = Math.max(0, Math.min(visible.length - 1, target));
      list
        ?.querySelectorAll('tbody tr')
        [focused]?.scrollIntoView({ block: 'nearest' });
      if (event.ctrlKey || event.metaKey) return;
      const next = keyboardSelection(
        visible,
        selected,
        anchor,
        focused,
        event.shiftKey
      );
      selected = next.selected;
      anchor = next.anchor;
    } else if (event.ctrlKey && event.key.toLowerCase() === 'a') {
      event.preventDefault();
      selected = visible.map((entry) => entry.path);
    } else if (event.key === 'Delete' && chosen.length) {
      event.preventDefault();
      void remove();
    } else if (event.key === 'Enter' && visible[focused]?.isDir) {
      event.preventDefault();
      open(visible[focused].path);
    } else if (event.key === 'Escape') {
      selected = [];
    }
  }

  async function download() {
    if (busy || loading || !chosen.length) return;
    busy = true;
    await attempt('Could not download', async () => {
      const result = await downloadSelection(
        connection.id,
        chosen.map(({ path, isDir, sizeKnown, size }) => ({
          path,
          isDir,
          size: sizeKnown ? size : 0,
        }))
      );
      if (!result) return;
      for (const problem of result.errors ?? [])
        addToast('error', `Not downloaded: ${problem}`, 10000);
      if (result.queued) showDock('transfers');
    });
    busy = false;
  }

  async function uploadFiles() {
    await attempt('Could not upload', async () => {
      const files = await selectFiles('Select files to upload');
      for (const file of files ?? [])
        await queueUpload(
          connection.id,
          file,
          inFolder(file.split(/[\\/]/).pop() || 'file')
        );
      if (files?.length) showDock('transfers');
    });
  }

  async function uploadFolder() {
    await attempt('Could not upload', async () => {
      const local = await selectDirectory('Select a folder to upload');
      if (!local) return;
      const name =
        local
          .replace(/[\\/]$/, '')
          .split(/[\\/]/)
          .pop() || 'folder';
      const jobs = await queueUploadDirectory(
        connection.id,
        local,
        inFolder(name)
      );
      if (jobs?.length) showDock('transfers');
      else addToast('info', 'This folder has no files to upload.');
    });
  }

  async function remove() {
    if (busy || loading || !chosen.length) return;
    const items = chosen.map(({ path, isDir }) => ({ path, isDir }));
    const names = items
      .slice(0, 5)
      .map((item) => `${nameOf(item.path)}${item.isDir ? ' (folder)' : ''}`);
    if (items.length > 5) names.push(`and ${items.length - 5} more`);
    const agreed = await ask({
      title:
        items.length === 1
          ? `Delete "${nameOf(items[0].path)}" from the server?`
          : `Delete ${items.length} items from the server?`,
      lines: [
        `Server: ${connection.host}, folder ${folder}`,
        names.join(', '),
        `${items.some((item) => item.isDir) ? 'Folders are deleted with everything in them. ' : ''}No backup is made, so this cannot be undone.`,
      ],
      action: 'Delete from server',
      danger: true,
    });
    if (!agreed) return;
    busy = true;
    if (
      await attempt('Could not delete everything', () =>
        deleteRemoteEntries(connection.id, items)
      )
    )
      addToast(
        'success',
        `${items.length === 1 ? `"${nameOf(items[0].path)}"` : `${items.length} items`} deleted from the server`
      );
    busy = false;
    await load(0);
  }

  const menu = (): MenuItem[] => [
    ...(chosen.length === 1 && chosen[0].isDir
      ? [{ label: 'Open', run: () => open(chosen[0].path) }]
      : []),
    { label: 'Download…', run: download, disabled: !ready },
    { label: 'Upload files…', run: uploadFiles, separated: true },
    { label: 'Upload folder…', run: uploadFolder },
    {
      label: 'Delete from server…',
      shortcut: 'Del',
      run: remove,
      disabled: !ready,
      danger: true,
      separated: true,
    },
  ];
</script>

<div class="toolbar">
  <button
    type="button"
    class="icon-button"
    aria-label="Back"
    title="Back (Alt+Left)"
    disabled={!back.length}
    onclick={goBack}><Icon name="back" size={15} /></button
  >
  <button
    type="button"
    class="icon-button"
    aria-label="Forward"
    title="Forward (Alt+Right)"
    disabled={!forward.length}
    onclick={goForward}><Icon name="forward" size={15} /></button
  >
  <button
    type="button"
    class="icon-button"
    aria-label="Parent folder"
    title="Parent folder (Backspace)"
    disabled={folder === root || folder === '/'}
    onclick={up}><Icon name="up" size={15} /></button
  >
  <form
    class="grow"
    onsubmit={(event) => {
      event.preventDefault();
      open(typed);
    }}
  >
    <input
      class="input mono"
      aria-label="Folder on {connection.host}"
      bind:value={typed}
    />
  </form>
  <button
    type="button"
    class="icon-button"
    aria-label="Reload folder"
    title="Reload folder"
    onclick={() => load(0)}><Icon name="refresh" size={15} /></button
  >
  <input
    class="input filter"
    data-find
    aria-label="Find in this folder"
    placeholder="Find in this folder"
    bind:value={search}
  />
</div>
<div class="toolbar">
  <button type="button" class="btn" onclick={uploadFiles}
    ><Icon name="upload" size={14} />Upload files…</button
  >
  <button type="button" class="btn" onclick={uploadFolder}
    ><Icon name="folderUp" size={14} />Upload folder…</button
  >
  <button type="button" class="btn" disabled={!ready} onclick={download}
    ><Icon name="download" size={14} />Download…</button
  >
  <button type="button" class="btn" disabled={!ready} onclick={remove}
    ><Icon name="trash" size={14} />Delete…</button
  >
  <span class="hint nowrap push-left"
    >{loading
      ? 'Reading the folder…'
      : chosen.length
        ? `${chosen.length} selected`
        : `${visible.length} items`}</span
  >
</div>
{#if error}
  <div class="empty">
    <p class="is-danger">Could not open this folder: {error}</p>
    <button type="button" class="btn" onclick={() => load(0)}>Try again</button>
  </div>
{:else}
  <!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
  <div
    class={['scroll table-scroll', { loading }]}
    bind:this={list}
    role="group"
    aria-label="Files on {connection.host}, folder {folder}"
    aria-busy={loading}
    tabindex="0"
    onkeydown={keydown}
    oncontextmenu={(event) => openMenu(event, `Files in ${folder}`, menu())}
  >
    <table class="grid selectable-rows">
      <thead
        ><tr><th>Name</th><th class="number">Size</th><th>Changed</th></tr
        ></thead
      >
      <tbody>
        {#if loading && !known}
          {#each [62, 40, 74, 51, 35, 58] as width}
            <tr class="skeleton" aria-hidden="true"
              ><td colspan="3"><span style:width="{width}%"></span></td></tr
            >
          {/each}
        {/if}
        {#each visible as entry, index (entry.path)}
          <tr
            aria-selected={selected.includes(entry.path)}
            class={{ focused: focused === index }}
            {...press((event) => choose(index, event))}
            ondblclick={() => entry.isDir && open(entry.path)}
            oncontextmenu={(event) => {
              if (!selected.includes(entry.path)) choose(index, event);
            }}
          >
            <td
              ><span class="cell-icon"
                ><Icon
                  name={getFileIcon(entry.path, entry.isDir)}
                  size={14}
                />{nameOf(entry.path)}</span
              ></td
            >
            <td class="number"
              >{entry.isDir
                ? 'Folder'
                : entry.sizeKnown
                  ? formatBytes(entry.size)
                  : 'Unknown'}</td
            >
            <td class="nowrap"
              >{entry.modified
                ? new Date(entry.modified).toLocaleString()
                : ''}</td
            >
          </tr>
        {/each}
      </tbody>
    </table>
    {#if !visible.length}
      <p class="empty">
        {loading
          ? '\u00a0'
          : search
            ? 'No name matches.'
            : 'This folder is empty.'}
      </p>
    {/if}
  </div>
{/if}
