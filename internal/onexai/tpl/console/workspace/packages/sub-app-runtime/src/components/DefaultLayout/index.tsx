import { type ReactNode } from 'react';
import { Outlet, useNavigate, useLocation } from 'react-router';
import { Layout, Menu, Avatar, Dropdown, App } from 'antd';
import {
  MenuFoldOutlined,
  MenuUnfoldOutlined,
  UserOutlined,
  LogoutOutlined,
  SettingOutlined,
  ExclamationCircleFilled,
} from '@ant-design/icons';
import type { MenuProps } from 'antd';
import { useUser, useAuth } from '@nexus/auth';
import { isInWujie } from '@nexus/app-config/wujie';
import { useMenu } from '../../hooks/useMenu';
import { useAppConfig } from '../../hooks/useAppConfig';
import { useAppStore } from '../../hooks/useAppStore';
import styles from './styles.module.scss';

const { Header, Sider, Content } = Layout;

/**
 * 默认布局 Props
 */
export interface DefaultLayoutProps {
  children?: ReactNode;
}

/**
 * 默认子应用布局
 *
 * 提供标准的 Header + Sider + Content 布局
 */
export function DefaultLayout({ children }: DefaultLayoutProps) {
  const navigate = useNavigate();
  const location = useLocation();
  const { modal } = App.useApp();
  const user = useUser();
  const { logout } = useAuth();
  const inWujie = isInWujie();

  // 从运行时 store 获取折叠状态
  const { collapsed, toggleCollapsed } = useAppStore();

  // 从配置获取
  const config = useAppConfig();
  const menu = useMenu();

  // 布局配置
  const layoutConfig = config.layout ?? {};
  const showHeader = layoutConfig.showHeader ?? true;
  const showSider = layoutConfig.showSider ?? true;
  const siderWidth = layoutConfig.siderWidth ?? 200;
  const siderCollapsedWidth = layoutConfig.siderCollapsedWidth ?? 80;

  // 主题配置
  const themeConfig = config.theme ?? {};

  const handleMenuClick: MenuProps['onClick'] = ({ key }) => {
    navigate(key);
  };

  // 获取当前选中的菜单项
  const getSelectedKey = () => {
    const path = location.pathname;
    if (path === '/' || path === '') return config.homePath;
    return path;
  };

  // 用户下拉菜单
  const userMenuItems: MenuProps['items'] = [
    {
      key: 'settings',
      icon: <SettingOutlined />,
      label: '个人设置',
    },
    {
      type: 'divider',
    },
    {
      key: 'logout',
      icon: <LogoutOutlined />,
      label: '退出登录',
      danger: true,
    },
  ];

  const handleLogout = () => {
    modal.confirm({
      title: '退出登录',
      icon: <ExclamationCircleFilled />,
      content: '确定退出登录吗？',
      okText: '确定',
      cancelText: '取消',
      onOk: () => {
        logout();
      },
    });
  };

  const handleUserMenuClick: MenuProps['onClick'] = ({ key }) => {
    if (key === 'logout') {
      handleLogout();
    }
  };

  // 渲染 Logo
  const renderLogo = () => {
    const logo = collapsed ? themeConfig.collapsedLogo : themeConfig.logo;

    if (!logo) {
      // 默认 Logo
      return collapsed ? (
        <span className={styles.logoIcon}>{config.name.substring(0, 2).toUpperCase()}</span>
      ) : (
        <span className={styles.logoText}>{config.name}</span>
      );
    }

    if (typeof logo === 'string') {
      return <img src={logo} alt={config.name} className={styles.logoImg} />;
    }

    return logo;
  };

  return (
    <Layout className={styles.layout}>
      {/* 独立运行模式下显示 Header */}
      {!inWujie && showHeader && (
        <Header className={styles.header}>
          <div className={styles.headerLeft}>
            {/* Logo */}
            <div className={styles.headerLogo} onClick={() => navigate(config.homePath)}>
              <div className={styles.headerLogoIcon}>
                <span className={styles.headerLogoGlyph}>
                  {config.name.substring(0, 1).toUpperCase()}
                </span>
              </div>
              <span className={styles.headerLogoText}>{config.name}</span>
            </div>
          </div>

          <div className={styles.headerRight}>
            {/* 额外的 Header 内容 */}
            {layoutConfig.headerExtra}

            {/* 用户信息 */}
            {user && (
              <Dropdown
                menu={{ items: userMenuItems, onClick: handleUserMenuClick }}
                placement="bottomRight"
              >
                <div className={styles.userInfo}>
                  <Avatar size="small" icon={<UserOutlined />} src={user.avatar} />
                  <span className={styles.userName}>{user.name}</span>
                </div>
              </Dropdown>
            )}
          </div>
        </Header>
      )}

      <Layout className={styles.innerLayout}>
        {showSider && (
          <Sider
            collapsible
            collapsed={collapsed}
            onCollapse={toggleCollapsed}
            width={siderWidth}
            collapsedWidth={siderCollapsedWidth}
            theme="light"
            className={styles.sider}
            trigger={
              <div className={styles.trigger}>
                {collapsed ? <MenuUnfoldOutlined /> : <MenuFoldOutlined />}
              </div>
            }
          >
            {/* Sider 顶部内容 */}
            {layoutConfig.siderHeader}

            {/* Logo */}
            <div className={styles.logo}>{renderLogo()}</div>

            {/* 菜单 */}
            <Menu
              mode="inline"
              selectedKeys={[getSelectedKey()]}
              items={menu}
              onClick={handleMenuClick}
              className={styles.menu}
            />

            {/* Sider 底部内容 */}
            {layoutConfig.siderFooter}
          </Sider>
        )}

        <Content className={styles.content}>
          {/* 使用 Outlet 渲染子路由 */}
          <Outlet />
          {children}
        </Content>
      </Layout>
    </Layout>
  );
}

export default DefaultLayout;
