import { lazy, Suspense, type FC, type ReactNode } from 'react';
import { Routes, Route, Navigate, useLocation } from 'react-router';
import { Spin } from 'antd';
import { MainLayout } from '@/layouts/MainLayout';
import { useUserStore } from '@/store/user';

// 懒加载页面
const LoginPage = lazy(() => import('@/pages/Login'));
const HomePage = lazy(() => import('@/pages/Home'));
const DocsPage = lazy(() => import('@/pages/Docs'));
const ProfilePage = lazy(() => import('@/pages/Profile'));
const SubAppPage = lazy(() => import('@/pages/SubApp'));
const NotFoundPage = lazy(() => import('@/pages/NotFound'));

// 加载中组件
const PageLoading = () => (
  <div className="flex h-full items-center justify-center">
    <Spin size="large" />
  </div>
);

// 路由守卫 - 需要登录
interface AuthGuardProps {
  children: ReactNode;
}

const AuthGuard: FC<AuthGuardProps> = ({ children }) => {
  const { token } = useUserStore();
  const location = useLocation();

  if (!token) {
    // 未登录，重定向到登录页，并保存当前路径
    return <Navigate to="/login" state={{ from: location.pathname }} replace />;
  }

  return <>{children}</>;
};

// 路由守卫 - 已登录则跳转
const GuestGuard: FC<AuthGuardProps> = ({ children }) => {
  const { token } = useUserStore();
  const location = useLocation();

  if (token) {
    // 已登录，重定向到首页或之前的页面
    const from = (location.state as { from?: string })?.from || '/home';
    return <Navigate to={from} replace />;
  }

  return <>{children}</>;
};

export function AppRoutes() {
  return (
    <Suspense fallback={<PageLoading />}>
      <Routes>
        {/* 登录页 - 无需登录 */}
        <Route
          path="/login"
          element={
            <GuestGuard>
              <LoginPage />
            </GuestGuard>
          }
        />

        {/* 主布局 - 需要登录 */}
        <Route
          path="/"
          element={
            <AuthGuard>
              <MainLayout />
            </AuthGuard>
          }
        >
          <Route index element={<Navigate to="/home" replace />} />
          <Route path="home" element={<HomePage />} />
          <Route path="docs" element={<DocsPage />} />
          <Route path="profile" element={<ProfilePage />} />
          <Route path="app/:appName/*" element={<SubAppPage />} />
          <Route path="*" element={<NotFoundPage />} />
        </Route>
      </Routes>
    </Suspense>
  );
}
