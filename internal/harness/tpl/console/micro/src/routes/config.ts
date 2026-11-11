import type { ComponentType } from 'react';

/**
 * 路由配置项
 */
export interface RouteConfig {
  /** 路由路径 */
  path: string;
  /** 页面组件（懒加载函数） */
  component?: () => Promise<{ default: ComponentType }>;
  /** 子路由 */
  children?: RouteConfig[];
  /** 是否为索引路由 */
  index?: boolean;
  /** 重定向目标 */
  redirect?: string;
}

/**
 * 路由配置
 * 添加新页面只需在此数组中添加配置项
 */
export const routeConfig: RouteConfig[] = [
  { path: '/', redirect: '/dashboard', index: true },
  { path: 'dashboard', component: () => import('@/pages/Dashboard') },
  { path: 'demo', component: () => import('@/pages/Demo') },
];
