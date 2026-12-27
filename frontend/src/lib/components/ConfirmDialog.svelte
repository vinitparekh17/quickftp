<script lang="ts">
  import { question } from '../workspace';
  import Dialog from './Dialog.svelte';

  const answer = (agreed: boolean) => $question?.answer(agreed);
</script>

{#if $question}
  <Dialog title={$question.title} width={460} onclose={() => answer(false)}>
    {#each $question.lines as line}<p class="question-line">{line}</p>{/each}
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
        class="btn {$question?.danger ? 'btn-danger' : 'btn-primary'}"
        onclick={() => answer(true)}>{$question?.action}</button
      >
    {/snippet}
  </Dialog>
{/if}
