import { useAppConfig } from './useAppConfig';
import type { RouteConfig } from '../types';

/**
 * 获取路由配置
 *
 * @returns 路由配置数组
 *
 * @example
 * ```tsx
 * function DebugRoutes() {
 *   const routes = useRoutes();
 *   return <pre>{JSON.stringify(routes, null, 2)}</pre>;
 * }
 * ```
 */
export function useRoutes(): RouteConfig[] {
  const config = useAppConfig();
  return config.routes;
}

/**
 * 获取登录页路径
 *
 * @returns 登录页路径
 */
export function useLoginPath(): string {
  const config = useAppConfig();
  return config.loginPath;
}

/**
 * 获取首页路径
 *
 * @returns 首页路径
 */
export function useHomePath(): string {
  const config = useAppConfig();
  return config.homePath;
}
