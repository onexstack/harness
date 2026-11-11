import { useAppConfigContext, useAppConfigContextSafe } from '../context';
import type { NormalizedSubAppConfig } from '../types';

/**
 * 获取应用配置
 *
 * @returns 应用配置对象
 * @throws 如果不在 SubApp 运行时内使用会抛出错误
 *
 * @example
 * ```tsx
 * function MyComponent() {
 *   const config = useAppConfig();
 *   return <div>App: {config.name}</div>;
 * }
 * ```
 */
export function useAppConfig(): NormalizedSubAppConfig {
  return useAppConfigContext();
}

/**
 * 安全获取应用配置（不抛出错误）
 *
 * @returns 应用配置对象，不在运行时内时返回 null
 *
 * @example
 * ```tsx
 * function MyComponent() {
 *   const config = useAppConfigSafe();
 *   if (!config) {
 *     return <div>Not in SubApp runtime</div>;
 *   }
 *   return <div>App: {config.name}</div>;
 * }
 * ```
 */
export function useAppConfigSafe(): NormalizedSubAppConfig | null {
  return useAppConfigContextSafe();
}

/**
 * 获取应用名称
 *
 * @returns 应用名称
 *
 * @example
 * ```tsx
 * function Header() {
 *   const appName = useAppName();
 *   return <h1>{appName}</h1>;
 * }
 * ```
 */
export function useAppName(): string {
  const config = useAppConfig();
  return config.name;
}
