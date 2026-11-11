import reactConfig from '@nexus/app-config/eslint/react';

export default [
  // 忽略自动生成的 API 代码
  {
    ignores: ['**/api/generated/**'],
  },
  ...reactConfig,
  // 允许 scripts 目录使用 console
  {
    files: ['scripts/**/*.js'],
    rules: {
      'no-console': 'off',
    },
  },
];
