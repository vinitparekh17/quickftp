<script lang="ts">
  import type { Question } from '../types';
  import { question } from '../workspace';
  import Dialog from './Dialog.svelte';

  const answer = (agreed: boolean) => $question?.answer(agreed);
</script>

<!-- Only the open question is asked; one that fades must not come back. -->
{#if $question}
  {#key $question}
    {@render dialog($question)}
  {/key}
{/if}

{#snippet dialog(q: Question)}
  <Dialog title={q.title} width={460} onclose={() => answer(false)}>
    {#each q.lines as line}<p class="question-line">{line}</p>{/each}
    {#snippet footer()}
      <!-- Enter must not agree by accident, so the focus starts on Cancel. -->
      <button
        type="button"
        class="btn"
        data-autofocus
        onclick={() => answer(false)}>Cancel</button
      >
      <button
        type="button"
        class="btn {q.danger ? 'btn-danger' : 'btn-primary'}"
        onclick={() => answer(true)}>{q.action}</button
      >
    {/snippet}
  </Dialog>
{/snippet}
