import { useMemo } from 'react';
import { useAppConfig } from './useAppConfig';
import { generateMenuFromRoutes } from '../utils/menuGenerator';
import type { MenuItem } from '../types';

/**
 * 获取菜单配置
 *
 * 优先使用用户配置的 menu，否则从 routes 自动生成
 *
 * @returns 菜单配置数组
 *
 * @example
 * ```tsx
 * function AppMenu() {
 *   const menu = useMenu();
 *   return <Menu items={menu} />;
 * }
 * ```
 */
export function useMenu(): MenuItem[] {
  const config = useAppConfig();

  return useMemo(() => {
    // 如果用户配置了 menu，直接使用
    if (config.menu && config.menu.length > 0) {
      return config.menu;
    }
    // 否则从 routes 自动生成
    return generateMenuFromRoutes(config.routes);
  }, [config.menu, config.routes]);
}
