import { createContext, useContext, useRef, type ReactNode } from 'react';
import { useStore } from 'zustand';
import { createAppStore } from '../store/appStore';
import type { AppStore, AppStoreApi } from '../types';

/**
 * App Store Context
 */
export const AppStoreContext = createContext<AppStoreApi | null>(null);

AppStoreContext.displayName = 'AppStoreContext';

/**
 * App Store Provider Props
 */
export interface AppStoreProviderProps {
  appName: string;
  children: ReactNode;
}

/**
 * App Store Provider
 * 创建并提供应用状态 Store
 */
export function AppStoreProvider({ appName, children }: AppStoreProviderProps) {
  // 使用 ref 确保 store 只创建一次
  const storeRef = useRef<AppStoreApi | null>(null);

  if (!storeRef.current) {
    storeRef.current = createAppStore(appName);
  }

  return <AppStoreContext.Provider value={storeRef.current}>{children}</AppStoreContext.Provider>;
}

/**
 * 获取 App Store（内部使用）
 * @throws 如果不在 Provider 内使用会抛出错误
 */
export function useAppStoreContext(): AppStoreApi {
  const store = useContext(AppStoreContext);
  if (!store) {
    throw new Error('[SubAppRuntime] useAppStoreContext must be used within AppStoreProvider');
  }
  return store;
}

/**
 * 使用 App Store 状态
 */
export function useAppStoreState(): AppStore;
export function useAppStoreState<T>(selector: (state: AppStore) => T): T;
export function useAppStoreState<T>(selector?: (state: AppStore) => T): T | AppStore {
  const store = useAppStoreContext();
  return useStore(store, selector ?? (state => state as unknown as T));
}
