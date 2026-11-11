import { defineConfig } from '@rslib/core';
import { pluginReact } from '@rsbuild/plugin-react';
import { pluginSass } from '@rsbuild/plugin-sass';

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
      'hooks/index': './src/hooks/index.ts',
      'components/index': './src/components/index.ts',
    },
  },
  output: {
    target: 'web',
    cleanDistPath: true,
    sourceMap: true,
  },
  plugins: [pluginReact(), pluginSass()],
});
