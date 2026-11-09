import { ConfigProvider, App as AntApp } from 'antd';
import zhCN from 'antd/locale/zh_CN';
import { BrowserRouter, MemoryRouter } from 'react-router';
import { isInWujie, getWujieRouteInfo } from '@nexus/app-config/wujie';
import { AuthProvider } from '@nexus/auth';
import { authConfig } from './auth/config';
import { AppRoutes } from './routes';

export function App() {
  // 判断是否在 wujie 环境中运行
  const inWujie = isInWujie();

  // 获取 wujie 传递的路由信息
  const { basePath, subPath } = getWujieRouteInfo();

  // wujie 环境使用 MemoryRouter，独立运行使用 BrowserRouter
  const Router = inWujie ? MemoryRouter : BrowserRouter;
  const routerProps = inWujie
    ? { initialEntries: [subPath] }
    : { basename: basePath || undefined };

  return (
    <ConfigProvider
      locale={zhCN}
      theme={{
        token: {
          colorPrimary: '#1677ff',
          borderRadius: 6,
        },
      }}
    >
      <AntApp>
        {/* 认证 Provider - enableWujieBridge 会自动处理微前端认证同步 */}
        <AuthProvider config={authConfig} enableWujieBridge={inWujie}>
          <Router {...routerProps}>
            <AppRoutes />
          </Router>
        </AuthProvider>
      </AntApp>
    </ConfigProvider>
  );
}
