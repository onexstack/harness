import { createContext, useContext, type ReactNode } from 'react';
import type { NormalizedSubAppConfig } from '../types';

/**
 * 应用配置 Context
 */
export const AppConfigContext = createContext<NormalizedSubAppConfig | null>(null);

AppConfigContext.displayName = 'AppConfigContext';

/**
 * 应用配置 Provider Props
 */
export interface AppConfigProviderProps {
  config: NormalizedSubAppConfig;
  children: ReactNode;
}

/**
 * 应用配置 Provider
 */
export function AppConfigProvider({ config, children }: AppConfigProviderProps) {
  return <AppConfigContext.Provider value={config}>{children}</AppConfigContext.Provider>;
}

/**
 * 获取应用配置（内部使用）
 * @throws 如果不在 Provider 内使用会抛出错误
 */
export function useAppConfigContext(): NormalizedSubAppConfig {
  const context = useContext(AppConfigContext);
  if (!context) {
    throw new Error('[SubAppRuntime] useAppConfigContext must be used within AppConfigProvider');
  }
  return context;
}

/**
 * 安全获取应用配置（不抛出错误）
 */
export function useAppConfigContextSafe(): NormalizedSubAppConfig | null {
  return useContext(AppConfigContext);
}
