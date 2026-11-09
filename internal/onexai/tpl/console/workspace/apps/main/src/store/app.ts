import { create } from 'zustand';
import { persist, createJSONStorage } from 'zustand/middleware';

// 环境类型定义
export type Environment = 'test' | 'prod';

// 历史环境 key 的迁移表：bg-* 已改名，bk-prod 已下线（回落到测试环境）
const LEGACY_ENVIRONMENTS: Record<string, Environment> = {
  'bg-test': 'test',
  'bg-prod': 'prod',
  'bk-prod': 'test',
};

export interface AppState {
  collapsed: boolean;
  theme: 'light' | 'dark';
  locale: string;
  environment: Environment;
  setCollapsed: (collapsed: boolean) => void;
  toggleCollapsed: () => void;
  setTheme: (theme: 'light' | 'dark') => void;
  setLocale: (locale: string) => void;
  setEnvironment: (environment: Environment) => void;
}

export const useAppStore = create<AppState>()(
  persist(
    set => ({
      collapsed: false,
      theme: 'light',
      locale: 'zh-CN',
      environment: 'test',
      setCollapsed: collapsed => set({ collapsed }),
      toggleCollapsed: () => set(state => ({ collapsed: !state.collapsed })),
      setTheme: theme => set({ theme }),
      setLocale: locale => set({ locale }),
      setEnvironment: environment => set({ environment }),
    }),
    {
      name: 'nexus-app-storage',
      version: 1,
      storage: createJSONStorage(() => localStorage),
      partialize: state => ({
        theme: state.theme,
        locale: state.locale,
        environment: state.environment,
      }),
      // 旧版本没有 version 字段（视为 0），这里把 bg-test/bg-prod/bk-prod 换成新 key
      migrate: (persisted, version) => {
        const state = { ...(persisted as Partial<AppState>) };
        if (version < 1) {
          const legacy = state.environment as string | undefined;
          state.environment = (legacy && LEGACY_ENVIRONMENTS[legacy]) || 'test';
        }
        return state as AppState;
      },
    }
  )
);
