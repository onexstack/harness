import { defineConfig } from '@rslib/core';

export default defineConfig({
  lib: [
    {
      format: 'esm',
      syntax: 'es2021',
      dts: true,
      source: {
        entry: {
          index: './src/index.ts',
        },
      },
      output: {
        target: 'web',
      },
    },
    {
      format: 'esm',
      syntax: 'es2021',
      dts: false,
      source: {
        entry: {
          cli: './src/cli.ts',
        },
      },
      output: {
        target: 'node',
      },
      banner: {
        js: '#!/usr/bin/env node',
      },
    },
  ],
  output: {
    cleanDistPath: true,
    sourceMap: true,
  },
});
