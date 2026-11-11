import { defineConfig } from '@rslib/core';

export default defineConfig({
  lib: [
    {
      format: 'esm',
      syntax: 'esnext',
      dts: true,
    },
  ],
  source: {
    entry: {
      index: './src/index.ts',
      rsbuild: './src/rsbuild/index.ts',
      tailwind: './src/tailwind/index.ts',
      wujie: './src/wujie/index.ts',
    },
  },
  output: {
    target: 'node',
  },
});
