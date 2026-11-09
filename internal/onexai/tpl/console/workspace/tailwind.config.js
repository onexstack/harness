import { createTailwindConfig } from '@nexus/app-config/tailwind';

export default createTailwindConfig({
  // 扫描所有应用和包的源文件
  content: ['./apps/*/src/**/*.{js,ts,jsx,tsx}', './packages/ui/src/**/*.{js,ts,jsx,tsx}'],
  // 顶层配置不需要重复包含 ui 包
  includeUiPackage: false,
});
