import { createRsbuildConfig } from '@nexus/app-config/rsbuild';

export default createRsbuildConfig({
  type: 'main',
  title: '__TITLE_CASE_NAME__',
  port: 3000,
  favicon: './public/favicon.ico',
  proxy: {
    '/api': {
      target: 'http://localhost:8080',
      changeOrigin: true,
    },
  },
});
