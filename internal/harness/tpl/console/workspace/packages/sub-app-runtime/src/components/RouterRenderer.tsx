import { lazy, Suspense, type ReactNode } from 'react';
import { Routes, Route, Navigate } from 'react-router';
import { Spin } from 'antd';
import { GuestGuard, SubAppAuthGuard } from '@nexus/auth';
import { isInWujie } from '@nexus/app-config/wujie';
import type { RouteConfig, NormalizedSubAppConfig } from '../types';
import { DefaultLayout } from './DefaultLayout';

// 懒加载登录页
const LoginPage = lazy(() => import('./LoginPage/LoginPage'));

/**
 * 页面加载中组件
 */
function PageLoading() {
  return (
    <div className="flex h-full items-center justify-center">
      <Spin size="large" />
    </div>
  );
}

/**
 * 渲染单个路由
 */
function renderRoute(route: RouteConfig): ReactNode {
  const { path, component, redirect, index, children } = route;

  // 重定向路由
  if (redirect) {
    return index ? (
      <Route key={path || 'index'} index element={<Navigate to={redirect} replace />} />
    ) : (
      <Route key={path} path={path} element={<Navigate to={redirect} replace />} />
    );
  }

  // 懒加载组件
  if (component) {
    const LazyComponent = lazy(component);
    const routeElement = (
      <Suspense fallback={<PageLoading />}>
        <LazyComponent />
      </Suspense>
    );

    return children ? (
      <Route key={path} path={path} element={routeElement}>
        {children.map(renderRoute)}
      </Route>
    ) : (
      <Route key={path} path={path} element={routeElement} />
    );
  }

  // 只有子路由没有组件的情况
  if (children && children.length > 0) {
    return (
      <Route key={path} path={path}>
        {children.map(renderRoute)}
      </Route>
    );
  }

  return null;
}

/**
 * 路由渲染器 Props
 */
export interface RouterRendererProps {
  config: NormalizedSubAppConfig;
}

/**
 * 路由渲染器
 *
 * 负责渲染所有路由，包括登录页和受保护的业务路由
 */
export function RouterRenderer({ config }: RouterRendererProps) {
  const inWujie = isInWujie();
  const { routes, loginPath, homePath, layout } = config;

  // 获取布局组件
  const LayoutComponent = layout?.component || DefaultLayout;

  return (
    <Routes>
      {/* 登录页 - 仅独立运行时需要，微前端模式下登录由主应用处理 */}
      {!inWujie && (
        <Route
          path={loginPath}
          element={
            <GuestGuard redirectTo={homePath}>
              <Suspense fallback={<PageLoading />}>
                <LoginPage />
              </Suspense>
            </GuestGuard>
          }
        />
      )}

      {/* 受保护的主布局路由 */}
      <Route
        path="/"
        element={
          <SubAppAuthGuard
            loginPath={loginPath}
            fallback={<PageLoading />}
            wujieFallback={
              <div className="flex h-full items-center justify-center text-gray-500">
                请从主应用登录后访问
              </div>
            }
          >
            <LayoutComponent>
              {/* 这里会被 Outlet 替换 */}
              <></>
            </LayoutComponent>
          </SubAppAuthGuard>
        }
      >
        {routes.map(renderRoute)}
      </Route>
    </Routes>
  );
}
