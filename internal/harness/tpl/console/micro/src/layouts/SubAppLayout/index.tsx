import { useState } from 'react';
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
import { menuItems } from './menuConfig';
import styles from './styles.module.scss';

const { Header, Sider, Content } = Layout;

export function SubAppLayout() {
  const [collapsed, setCollapsed] = useState(false);
  const navigate = useNavigate();
  const location = useLocation();
  const { modal } = App.useApp();
  const user = useUser();
  const { logout } = useAuth();
  const inWujie = isInWujie();

  const handleMenuClick: MenuProps['onClick'] = ({ key }) => {
    navigate(key);
  };

  // 获取当前选中的菜单项
  const getSelectedKey = () => {
    const path = location.pathname;
    if (path === '/' || path === '') return '/dashboard';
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

  return (
    <Layout className={styles.layout}>
      {/* 独立运行模式下显示 Header */}
      {!inWujie && (
        <Header className={styles.header}>
          <div className={styles.headerLeft}>
            {/* Logo */}
            <div className={styles.headerLogo} onClick={() => navigate('/dashboard')}>
              <div className={styles.headerLogoIcon}>
                <span className={styles.headerLogoGlyph}>B</span>
              </div>
              <span className={styles.headerLogoText}>__PASCAL_NAME__</span>
            </div>
          </div>

          <div className={styles.headerRight}>
            {/* 用户信息 */}
            {user && (
              <Dropdown
                menu={{ items: userMenuItems, onClick: handleUserMenuClick }}
                placement="bottomRight"
              >
                <div className={styles.userInfo}>
                  <Avatar
                    size="small"
                    icon={<UserOutlined />}
                    src={user.avatar}
                  />
                  <span className={styles.userName}>{user.name}</span>
                </div>
              </Dropdown>
            )}
          </div>
        </Header>
      )}

      <Layout className={styles.innerLayout}>
        <Sider
          collapsible
          collapsed={collapsed}
          onCollapse={setCollapsed}
          theme="light"
          className={styles.sider}
          trigger={
            <div className={styles.trigger}>
              {collapsed ? <MenuUnfoldOutlined /> : <MenuFoldOutlined />}
            </div>
          }
        >
          <div className={styles.logo}>
            {collapsed ? (
              <span className={styles.logoIcon}>__ABBREVIATE__</span>
            ) : (
              <span className={styles.logoText}>__PASCAL_NAME__</span>
            )}
          </div>
          <Menu
            mode="inline"
            selectedKeys={[getSelectedKey()]}
            items={menuItems}
            onClick={handleMenuClick}
            className={styles.menu}
          />
        </Sider>
        <Content className={styles.content}>
          <Outlet />
        </Content>
      </Layout>
    </Layout>
  );
}
