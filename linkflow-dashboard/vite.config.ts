import tailwindcss from '@tailwindcss/vite';
import react from '@vitejs/plugin-react';
import path from 'path';
import {defineConfig} from 'vite';

export default defineConfig(({ mode }) => {
  // --mode desktop -> dist/ (the Tauri frontend); anything else -> dist-web/, the online
  // version that the Go server (../server) serves from its WEB_DIR.
  const isDesktopBuild = mode === 'desktop';
  return {
    plugins: [react(), tailwindcss()],
    build: {
      outDir: isDesktopBuild ? 'dist' : 'dist-web',
      emptyOutDir: true,
    },
    resolve: {
      alias: {
        '@': path.resolve(__dirname, '.'),
      },
    },
    server: {
      // HMR is disabled in AI Studio via DISABLE_HMR env var.
      // Do not modifyâfile watching is disabled to prevent flickering during agent edits.
      hmr: process.env.DISABLE_HMR !== 'true',
      // Disable file watching when DISABLE_HMR is true to save CPU during agent edits.
      // src-tauri/target is Cargo's own build output, not app source — watching
      // it races Cargo writing the debug .dll mid-build (Windows throws EBUSY on
      // that watch() call, which crashes the whole dev server via an uncaught
      // FSWatcher 'error' event, not just skips the file), so it's excluded
      // regardless of the HMR toggle above.
      watch: process.env.DISABLE_HMR === 'true' ? null : { ignored: ['**/src-tauri/target/**'] },
    },
  };
});
