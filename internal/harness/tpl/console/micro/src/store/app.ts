import { create } from 'zustand';
import { persist, createJSONStorage } from 'zustand/middleware';

export interface AppState {
  /** 侧边栏折叠状态 */
  collapsed: boolean;
  /** 主题 */
  theme: 'light' | 'dark';
  /** 语言 */
  locale: 'zh-CN' | 'en-US';
  /** 设置侧边栏折叠状态 */
  setCollapsed: (collapsed: boolean) => void;
  /** 切换侧边栏折叠状态 */
  toggleCollapsed: () => void;
  /** 设置主题 */
  setTheme: (theme: 'light' | 'dark') => void;
  /** 设置语言 */
  setLocale: (locale: 'zh-CN' | 'en-US') => void;
}

export const useAppStore = create<AppState>()(
  persist(
    set => ({
      collapsed: false,
      theme: 'light',
      locale: 'zh-CN',
      setCollapsed: collapsed => set({ collapsed }),
      toggleCollapsed: () => set(state => ({ collapsed: !state.collapsed })),
      setTheme: theme => set({ theme }),
      setLocale: locale => set({ locale }),
    }),
    {
      name: '__NAME__-app-storage',
      storage: createJSONStorage(() => localStorage),
      partialize: state => ({
        theme: state.theme,
        locale: state.locale,
      }),
    }
  )
);
