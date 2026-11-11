import { lazy, Suspense, type ReactNode } from 'react';
import { Routes, Route, Navigate } from 'react-router';
import { Spin } from 'antd';
import { SubAppAuthGuard, GuestGuard } from '@nexus/auth';
import { isInWujie } from '@nexus/app-config/wujie';
import { SubAppLayout } from '@/layouts/SubAppLayout';
import { routeConfig, type RouteConfig } from './config';

// 懒加载登录页
const LoginPage = lazy(() => import('@/pages/Login'));

/**
 * 加载中组件
 */
const PageLoading = () => (
  <div className="flex h-full items-center justify-center">
    <Spin size="large" />
  </div>
);

/**
 * 渲染单个路由
 */
function renderRoute(route: RouteConfig): ReactNode {
  const { path, component, redirect, index, children } = route;

  // 重定向路由
  if (redirect) {
    return index ? (
      <Route key={path} index element={<Navigate to={redirect} replace />} />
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

  return null;
}

/**
 * 应用路由
 */
export function AppRoutes() {
  const inWujie = isInWujie();

  return (
    <Routes>
      {/* 登录页 - 仅独立运行时需要，微前端模式下登录由主应用处理 */}
      {!inWujie && (
        <Route
          path="/login"
          element={
            <GuestGuard redirectTo="/dashboard">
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
            loginPath="/login"
            fallback={<PageLoading />}
            wujieFallback={
              <div className="flex h-full items-center justify-center text-gray-500">
                请从主应用登录后访问
              </div>
            }
          >
            <SubAppLayout />
          </SubAppAuthGuard>
        }
      >
        {routeConfig.map(renderRoute)}
      </Route>
    </Routes>
  );
}
