import type { SubAppConfig, NormalizedSubAppConfig } from '../types';

/**
 * 默认配置值
 */
const DEFAULT_CONFIG = {
  loginPath: '/login',
  homePath: '/dashboard',
} as const;

/**
 * 规范化应用配置
 *
 * 将用户配置转换为完整的内部配置
 *
 * @param config - 用户提供的配置
 * @returns 规范化后的配置
 */
export function normalizeConfig(config: SubAppConfig): NormalizedSubAppConfig {
  return {
    name: config.name,
    routes: config.routes,
    menu: config.menu,
    auth: config.auth,
    theme: config.theme,
    i18n: config.i18n,
    layout: config.layout,
    setupMock: config.setupMock,
    loginPath: config.loginPath ?? DEFAULT_CONFIG.loginPath,
    homePath: config.homePath ?? DEFAULT_CONFIG.homePath,
  };
}

/**
 * 校验配置
 *
 * @param config - 应用配置
 * @throws 如果配置无效
 */
export function validateConfig(config: SubAppConfig): void {
  if (!config.name) {
    throw new Error('[SubAppRuntime] 配置错误: name 是必填项');
  }

  if (!config.routes || config.routes.length === 0) {
    throw new Error('[SubAppRuntime] 配置错误: 至少需要配置一个路由');
  }

  if (!config.auth) {
    throw new Error('[SubAppRuntime] 配置错误: auth 配置是必填项');
  }

  // 校验路由配置
  config.routes.forEach((route, index) => {
    if (!route.path && !route.index) {
      throw new Error(`[SubAppRuntime] 配置错误: 路由 ${index} 缺少 path`);
    }
  });
}
