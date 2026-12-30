<script lang="ts">
  import { attempt, editConnection } from '../actions';
  import { formatDateTime } from '../deploymentUtils';
  import type { ConnectionDTO, ProductionRuleDTO } from '../types';
  import { getProductionRules, setProductionException } from '../wailsjs';

  let {
    connection,
    withoutBackup,
    blocked = $bindable(),
  }: {
    connection: ConnectionDTO;
    withoutBackup: boolean;
    blocked: boolean;
  } = $props();

  let rules: ProductionRuleDTO[] = $state.raw([]);
  let loaded = $state(false);
  let asking = $state('');
  let reason = $state('');
  let saving = $state(false);

  const shown = $derived(
    rules.filter((rule) => rule.key !== 'no_backup' || withoutBackup)
  );
  // The backend checks this again. Until it has answered, nothing can start.
  $effect(() => {
    blocked = !loaded || shown.some((rule) => !rule.reason);
  });

  // The profile is a new object whenever it was loaded again.
  let generation = 0;
  $effect(() => {
    const { id } = connection;
    const mine = ++generation;
    void attempt('Could not read the rules for production', async () => {
      const result = await getProductionRules(id);
      if (mine !== generation) return;
      rules = result ?? [];
      loaded = true;
    });
    return () => (loaded = false);
  });

  async function save(rule: string, text: string) {
    saving = true;
    const { id } = connection;
    if (
      await attempt(
        text
          ? 'Could not record the exception'
          : 'Could not remove the exception',
        async () => {
          const result = await setProductionException(id, rule, text);
          if (connection.id === id) rules = result ?? [];
        }
      )
    )
      asking = reason = '';
    saving = false;
  }
</script>

{#each shown as rule (rule.key)}
  {#if rule.reason}
    <p class="hint">
      Exception for production since {formatDateTime(rule.recordedAt)}: {rule.text}.
      Reason: <span class="selectable">{rule.reason}</span>.
      <button
        type="button"
        class="link"
        disabled={saving}
        onclick={() => save(rule.key, '')}>Remove exception</button
      >
    </p>
  {:else}
    <div class="notice notice-error">
      <p><strong>Blocked for production:</strong> {rule.text}.</p>
      {#if asking === rule.key}
        <form
          class="with-button"
          onsubmit={(event) => {
            event.preventDefault();
            if (reason.trim()) void save(rule.key, reason.trim());
          }}
        >
          <!-- svelte-ignore a11y_autofocus -->
          <input
            class="input"
            aria-label="Reason for the exception"
            placeholder="Reason, it is saved with every run"
            maxlength="500"
            autofocus
            bind:value={reason}
          />
          <button class="btn" disabled={saving || !reason.trim()}
            >Record exception</button
          >
          <button type="button" class="btn" onclick={() => (asking = '')}
            >Cancel</button
          >
        </form>
      {:else}
        <p>
          {#if rule.key !== 'no_backup'}
            <button
              type="button"
              class="link"
              onclick={() => editConnection(connection.id)}
              >Change the connection…</button
            >
            or
          {:else}Choose a backup, or
          {/if}
          <button
            type="button"
            class="link"
            onclick={() => {
              asking = rule.key;
              reason = '';
            }}>record an exception…</button
          >
        </p>
      {/if}
    </div>
  {/if}
{/each}
