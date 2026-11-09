import { defineConfig } from '@rslib/core';

export default defineConfig({
  lib: [
    {
      format: 'esm',
      syntax: 'es2021',
      dts: true,
    },
  ],
  source: {
    entry: {
      index: './src/index.ts',
      browser: './src/browser.ts',
      'handlers/index': './src/handlers/index.ts',
    },
  },
  output: {
    target: 'web',
  },
});
