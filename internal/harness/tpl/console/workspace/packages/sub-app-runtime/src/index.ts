/**
 * @nexus/sub-app-runtime
 *
 * Sub-app runtime framework for Nexus micro-frontend platform.
 * Encapsulates core logic and provides a simple configuration-based API.
 *
 * @example
 * ```tsx
 * // main.ts - 极简入口
 * import { createSubApp } from '@nexus/sub-app-runtime';
 * import config from './app.config';
 *
 * createSubApp(config);
 * ```
 *
 * @example
 * ```tsx
 * // app.config.ts - 配置文件
 * import { defineConfig } from '@nexus/sub-app-runtime';
 *
 * export default defineConfig({
 *   name: 'my-app',
 *   routes: [...],
 *   auth: {...},
 * });
 * ```
 */

// 核心入口函数
export { createSubApp, defineConfig } from './createSubApp';

// 类型导出
export type {
  // 路由相关
  RouteConfig,
  RouteMeta,
  MenuItem,
  // 配置相关
  SubAppConfig,
  NormalizedSubAppConfig,
  ThemeConfig,
  I18nConfig,
  LayoutConfig,
  ApiConfig,
  // 状态相关
  AppState,
  AppActions,
  AppStore,
  AppStoreApi,
  ExtendedAppState,
  ExtendStoreCreator,
} from './types';

// Hooks 导出
export {
  // 应用配置
  useAppConfig,
  useAppConfigSafe,
  useAppName,
  // 应用状态
  useAppStore,
  useAppStoreSelector,
  useCollapsed,
  useTheme,
  useLocale,
  // 菜单
  useMenu,
  // 路由
  useRoutes,
  useLoginPath,
  useHomePath,
} from './hooks';

// 组件导出（高级用法）
export {
  AppShell,
  RouterRenderer,
  DefaultLayout,
  LoginPage,
  type AppShellProps,
  type RouterRendererProps,
  type DefaultLayoutProps,
} from './components';

// Context 导出（高级用法）
export {
  AppConfigContext,
  AppConfigProvider,
  AppStoreContext,
  AppStoreProvider,
  type AppConfigProviderProps,
  type AppStoreProviderProps,
} from './context';

// 工具函数导出
export { generateMenuFromRoutes, flattenRoutes } from './utils/menuGenerator';
export { normalizeConfig, validateConfig } from './utils/configNormalizer';
