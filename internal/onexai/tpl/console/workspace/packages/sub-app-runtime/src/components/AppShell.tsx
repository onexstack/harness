import { ConfigProvider, App as AntApp } from 'antd';
import zhCN from 'antd/locale/zh_CN';
import enUS from 'antd/locale/en_US';
import { BrowserRouter, MemoryRouter } from 'react-router';
import { isInWujie, getWujieRouteInfo } from '@nexus/app-config/wujie';
import { AuthProvider } from '@nexus/auth';
import { AppConfigProvider } from '../context/AppConfigContext';
import { AppStoreProvider } from '../context/AppStoreContext';
import { RouterRenderer } from './RouterRenderer';
import type { NormalizedSubAppConfig } from '../types';

/**
 * AppShell Props
 */
export interface AppShellProps {
  config: NormalizedSubAppConfig;
}

/**
 * 应用壳组件
 *
 * 封装了所有运行时所需的 Provider 和路由
 */
export function AppShell({ config }: AppShellProps) {
  // 判断是否在 wujie 环境中运行
  const inWujie = isInWujie();

  // 获取 wujie 传递的路由信息
  const { basePath, subPath } = getWujieRouteInfo();

  // wujie 环境使用 MemoryRouter，独立运行使用 BrowserRouter
  const Router = inWujie ? MemoryRouter : BrowserRouter;
  const routerProps = inWujie ? { initialEntries: [subPath] } : { basename: basePath || undefined };

  // 解析主题配置
  const themeToken = {
    colorPrimary: config.theme?.primaryColor ?? '#1677ff',
    borderRadius: config.theme?.borderRadius ?? 6,
  };

  // 解析语言配置
  const locale = config.i18n?.defaultLocale === 'en-US' ? enUS : zhCN;

  return (
    <ConfigProvider locale={locale} theme={{ token: themeToken }}>
      <AntApp>
        <AppStoreProvider appName={config.name}>
          <AppConfigProvider config={config}>
            {/* 认证 Provider - enableWujieBridge 会自动处理微前端认证同步 */}
            <AuthProvider config={config.auth} enableWujieBridge={inWujie}>
              <Router {...routerProps}>
                <RouterRenderer config={config} />
              </Router>
            </AuthProvider>
          </AppConfigProvider>
        </AppStoreProvider>
      </AntApp>
    </ConfigProvider>
  );
}
