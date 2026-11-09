import { createWujieEntry } from '@nexus/app-config/wujie';
import { AppShell } from './components/AppShell';
import { normalizeConfig, validateConfig } from './utils/configNormalizer';
import type { SubAppConfig } from './types';

/**
 * 创建子应用
 *
 * 这是子应用的唯一入口函数，封装了所有运行时核心逻辑。
 * 用户只需要提供配置，无需关心内部实现。
 *
 * @param config - 子应用配置
 *
 * @example
 * ```tsx
 * // main.ts
 * import { createSubApp } from '@nexus/sub-app-runtime';
 * import config from './app.config';
 *
 * createSubApp(config);
 * ```
 *
 * @example
 * ```tsx
 * // 带样式导入
 * import { createSubApp } from '@nexus/sub-app-runtime';
 * import config from './app.config';
 * import './styles/custom.scss';
 *
 * createSubApp(config);
 * ```
 */
export function createSubApp(config: SubAppConfig): void {
  // 校验配置
  validateConfig(config);

  // 规范化配置
  const normalizedConfig = normalizeConfig(config);

  // 创建 Wujie 入口
  createWujieEntry({
    render: () => <AppShell config={normalizedConfig} />,
    setupMock: config.setupMock,
  });
}

/**
 * 定义子应用配置（带类型提示）
 *
 * 这是一个辅助函数，提供完整的 TypeScript 类型提示。
 *
 * @param config - 子应用配置
 * @returns 原样返回配置
 *
 * @example
 * ```tsx
 * // app.config.ts
 * import { defineConfig } from '@nexus/sub-app-runtime';
 *
 * export default defineConfig({
 *   name: 'my-app',
 *   routes: [
 *     { path: '/', redirect: '/dashboard', index: true },
 *     { path: 'dashboard', component: () => import('@/pages/Dashboard') },
 *   ],
 *   auth: {
 *     provider: 'ldap',
 *     // ...
 *   },
 * });
 * ```
 */
export function defineConfig<TExtend = object>(
  config: SubAppConfig<TExtend>
): SubAppConfig<TExtend> {
  return config;
}
