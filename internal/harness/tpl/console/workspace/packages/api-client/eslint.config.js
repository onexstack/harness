import baseConfig from '@nexus/app-config/eslint/base';

export default [
  ...baseConfig,
  {
    ignores: ['src/generated/**'],
  },
];
