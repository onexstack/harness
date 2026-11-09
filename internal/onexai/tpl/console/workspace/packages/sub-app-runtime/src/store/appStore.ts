import { createStore } from 'zustand';
import { persist, createJSONStorage } from 'zustand/middleware';
import type { AppStore, AppStoreApi } from '../types';

/**
 * 创建应用状态 Store
 *
 * @param appName - 应用名称，用于生成存储 key
 * @returns Zustand store
 */
export function createAppStore(appName: string): AppStoreApi {
  return createStore<AppStore>()(
    persist(
      set => ({
        // 状态
        collapsed: false,
        theme: 'light',
        locale: 'zh-CN',

        // Actions
        setCollapsed: collapsed => set({ collapsed }),
        toggleCollapsed: () => set(state => ({ collapsed: !state.collapsed })),
        setTheme: theme => set({ theme }),
        setLocale: locale => set({ locale }),
      }),
      {
        name: `${appName}-app-storage`,
        storage: createJSONStorage(() => localStorage),
        // 只持久化部分状态
        partialize: state => ({
          theme: state.theme,
          locale: state.locale,
          collapsed: state.collapsed,
        }),
      }
    )
  );
}
