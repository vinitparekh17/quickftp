/** Handlers that act when the mouse button goes down, as menus and lists do in
    Windows. That is a tenth of a second sooner than a click. Only for choices that
    can be undone: anything that changes a server or deletes something uses onclick. */
export function press(run: (event: MouseEvent) => void) {
  return {
    onmousedown: (event: MouseEvent) => {
      if (event.button !== 0) return;
      // The browser would give the focus to the button after the action.
      event.preventDefault();
      run(event);
    },
    // A key or a screen reader sends a click without a mouse button.
    onclick: (event: MouseEvent) => {
      if (event.detail === 0) run(event);
    },
  };
}
