import { useMemo } from 'react';
import { ConfigProvider, App as AntApp, theme } from 'antd';
import zhCN from 'antd/locale/zh_CN';
import enUS from 'antd/locale/en_US';
import { BrowserRouter } from 'react-router';
import { useAppStore } from './store/app';
import { AppRoutes } from './routes';

const localeMap = {
  'zh-CN': zhCN,
  'en-US': enUS,
};

export function App() {
  const { theme: themeMode, locale } = useAppStore();

  const antdTheme = useMemo(
    () => ({
      algorithm: themeMode === 'dark' ? theme.darkAlgorithm : theme.defaultAlgorithm,
      token: {
        colorPrimary: '#1677ff',
        borderRadius: 6,
      },
    }),
    [themeMode]
  );

  const antdLocale = localeMap[locale as keyof typeof localeMap] || zhCN;

  return (
    <ConfigProvider locale={antdLocale} theme={antdTheme}>
      <AntApp>
        <BrowserRouter>
          <AppRoutes />
        </BrowserRouter>
      </AntApp>
    </ConfigProvider>
  );
}
