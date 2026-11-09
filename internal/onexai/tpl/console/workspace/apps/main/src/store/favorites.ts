import { create } from 'zustand';
import { persist, createJSONStorage } from 'zustand/middleware';

export interface FavoritesState {
  /** 收藏的应用名称列表 */
  favoriteApps: string[];
  /** 添加收藏 */
  addFavorite: (appName: string) => void;
  /** 移除收藏 */
  removeFavorite: (appName: string) => void;
  /** 切换收藏状态 */
  toggleFavorite: (appName: string) => void;
  /** 检查是否已收藏 */
  isFavorite: (appName: string) => boolean;
}

export const useFavoritesStore = create<FavoritesState>()(
  persist(
    (set, get) => ({
      favoriteApps: [],
      addFavorite: appName =>
        set(state => ({
          favoriteApps: state.favoriteApps.includes(appName)
            ? state.favoriteApps
            : [...state.favoriteApps, appName],
        })),
      removeFavorite: appName =>
        set(state => ({
          favoriteApps: state.favoriteApps.filter(name => name !== appName),
        })),
      toggleFavorite: appName => {
        const { favoriteApps } = get();
        if (favoriteApps.includes(appName)) {
          set({ favoriteApps: favoriteApps.filter(name => name !== appName) });
        } else {
          set({ favoriteApps: [...favoriteApps, appName] });
        }
      },
      isFavorite: appName => get().favoriteApps.includes(appName),
    }),
    {
      name: 'nexus-favorites-storage',
      storage: createJSONStorage(() => localStorage),
    }
  )
);
