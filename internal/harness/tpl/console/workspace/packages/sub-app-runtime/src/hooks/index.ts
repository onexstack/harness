/**
 * SubApp Runtime Hooks
 */

// 应用配置
export { useAppConfig, useAppConfigSafe, useAppName } from './useAppConfig';

// 应用状态
export { useAppStore, useAppStoreSelector, useCollapsed, useTheme, useLocale } from './useAppStore';

// 菜单
export { useMenu } from './useMenu';

// 路由
export { useRoutes, useLoginPath, useHomePath } from './useRoutes';
