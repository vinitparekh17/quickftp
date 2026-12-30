import '@fontsource/ibm-plex-sans/latin-400.css';
import '@fontsource/ibm-plex-sans/latin-600.css';
import '@fontsource/ibm-plex-sans/latin-ext-400.css';
import '@fontsource/ibm-plex-sans/latin-ext-600.css';
import '@fontsource/ibm-plex-mono/latin-400.css';
import '@fontsource/ibm-plex-mono/latin-600.css';
import '@fontsource/ibm-plex-mono/latin-ext-400.css';
import './styles/global.css';
import { mount } from 'svelte';
import App from './App.svelte';

// With the fonts there first, no text changes its width after it is shown. They
// are part of the program; if one fails, the window opens with a system font.
await Promise.race([
  Promise.allSettled(
    ['400 1em', '600 1em'].flatMap((style) => [
      document.fonts.load(`${style} 'IBM Plex Sans'`),
      document.fonts.load(`${style} 'IBM Plex Mono'`),
    ])
  ),
  new Promise((resolve) => setTimeout(resolve, 500)),
]);

const app = mount(App, { target: document.getElementById('app')! });

export default app;
