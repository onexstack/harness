import { defineConfig } from '@rslib/core';
import { pluginReact } from '@rsbuild/plugin-react';
import { pluginSass } from '@rsbuild/plugin-sass';

export default defineConfig({
  lib: [
    {
      format: 'esm',
      syntax: 'es2021',
      dts: true,
      banner: {
        js: '"use client";',
      },
    },
  ],
  source: {
    entry: {
      index: './src/index.ts',
    },
  },
  output: {
    target: 'web',
    cleanDistPath: true,
    sourceMap: true,
    externals: ['react', 'react-dom', 'antd'],
    cssModules: {
      localIdentName: '[name]__[local]___[hash:base64:5]',
    },
  },
  plugins: [pluginReact(), pluginSass()],
});
