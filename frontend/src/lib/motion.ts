// Everything answers at once; motion only shows where something came from or went.
// Opening is done in global.css. This is for elements that leave.
import { cubicOut } from 'svelte/easing';

export const still = matchMedia('(prefers-reduced-motion: reduce)');

/** Keeps an element while it fades. It can no longer be clicked. */
export function fade(node: Element, { duration = 110, move = -4 } = {}) {
  (node as HTMLElement).style.pointerEvents = 'none';
  return {
    duration: still.matches ? 0 : duration,
    easing: cubicOut,
    css: (t: number, u: number) =>
      `opacity: ${t}; transform: translateY(${u * move}px)`,
  };
}
