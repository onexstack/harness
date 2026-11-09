import { type ReactNode } from 'react';
import type { RouteConfig, MenuItem } from '../types';

/**
 * 解析图标配置
 *
 * 标准：仅支持 ReactNode（JSX 元素）
 * 使用方式：icon: <DashboardOutlined />
 *
 * @param icon - 图标配置（ReactNode）
 * @returns ReactNode 或 undefined
 */
function resolveIcon(icon: ReactNode | undefined): ReactNode | undefined {
  // 直接返回，不做任何转换
  // 如果传入的不是 ReactNode，TypeScript 会在编译时报错
  return icon;
}

/**
 * 从路由配置自动生成菜单
 *
 * @param routes - 路由配置数组
 * @param parentPath - 父路径（用于递归）
 * @returns 菜单配置数组
 */
export function generateMenuFromRoutes(routes: RouteConfig[], parentPath: string = ''): MenuItem[] {
  return routes
    .filter(route => {
      // 过滤掉隐藏的路由
      if (route.meta?.hidden) return false;
      // 过滤掉没有标题的路由（除非有子路由）
      if (!route.meta?.title && !route.children?.length) return false;
      // 过滤掉重定向路由
      if (route.redirect) return false;
      // 过滤掉索引路由
      if (route.index) return false;
      return true;
    })
    .map(route => {
      const fullPath = route.path.startsWith('/')
        ? route.path
        : `${parentPath}/${route.path}`.replace(/\/+/g, '/');

      const menuItem: MenuItem = {
        key: fullPath,
        icon: resolveIcon(route.meta?.icon),
        label: route.meta?.title || route.path,
      };

      // 递归处理子路由
      if (route.children && route.children.length > 0) {
        const children = generateMenuFromRoutes(route.children, fullPath);
        if (children.length > 0) {
          return {
            ...menuItem,
            children,
          };
        }
      }

      return menuItem;
    });
}

/**
 * 将路由配置扁平化
 *
 * @param routes - 路由配置数组
 * @param parentPath - 父路径（用于递归）
 * @returns 扁平化的路由配置数组
 */
export function flattenRoutes(
  routes: RouteConfig[],
  parentPath: string = ''
): Array<RouteConfig & { fullPath: string }> {
  const result: Array<RouteConfig & { fullPath: string }> = [];

  routes.forEach(route => {
    const fullPath = route.path.startsWith('/')
      ? route.path
      : `${parentPath}/${route.path}`.replace(/\/+/g, '/');

    result.push({ ...route, fullPath });

    if (route.children && route.children.length > 0) {
      result.push(...flattenRoutes(route.children, fullPath));
    }
  });

  return result;
}
