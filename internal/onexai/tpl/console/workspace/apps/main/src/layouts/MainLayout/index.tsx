import { Outlet, useNavigate, useLocation } from 'react-router';
import { Layout, Avatar, Dropdown, App, Button, type MenuProps } from 'antd';
import {
  HomeOutlined,
  UserOutlined,
  LogoutOutlined,
  ExclamationCircleFilled,
  ReadOutlined,
  DollarOutlined,
  CustomerServiceOutlined,
} from '@ant-design/icons';
import { useTranslation } from 'react-i18next';
import { useUserStore } from '@/store/user';
import { AppMenuPopover } from '@/components/AppMenuPopover';
import { ThemeSwitcher } from '@/components/ThemeSwitcher';
import { LanguageSwitcher } from '@/components/LanguageSwitcher';
import { EnvironmentSwitcher } from '@/components/EnvironmentSwitcher';
import { PageTransition } from '@/components/PageTransition';
import styles from './styles.module.scss';

const { Header, Content, Footer } = Layout;

export function MainLayout() {
  const navigate = useNavigate();
  const location = useLocation();
  const { t } = useTranslation();
  const { modal } = App.useApp();
  const { user, logout } = useUserStore();

  // 用户下拉菜单
  const userMenuItems: MenuProps['items'] = [
    {
      key: 'profile',
      icon: <UserOutlined />,
      label: t('个人中心'),
    },
    {
      type: 'divider',
    },
    {
      key: 'logout',
      icon: <LogoutOutlined />,
      label: t('退出登录'),
      danger: true,
    },
  ];

  const handleLogout = () => {
    modal.confirm({
      title: t('退出登录'),
      icon: <ExclamationCircleFilled />,
      content: t('确定退出登录吗'),
      okText: t('确定'),
      cancelText: t('取消'),
      onOk: () => {
        logout();
        navigate('/login', { replace: true });
      },
    });
  };

  const handleUserMenuClick: MenuProps['onClick'] = ({ key }) => {
    if (key === 'logout') {
      handleLogout();
    } else if (key === 'profile') {
      navigate('/profile');
    }
  };

  const isHomePage = location.pathname === '/home' || location.pathname === '/';
  const isDocsPage = location.pathname.startsWith('/docs');
  const isBillingPage = location.pathname.startsWith('/billing');
  const isSupportPage = location.pathname.startsWith('/support');
  // 判断是否是子应用页面
  const isSubAppPage = location.pathname.startsWith('/app/');

  return (
    <Layout className={styles.layout}>
      <Header className={styles.header}>
        <div className={styles.headerLeft}>
          {/* Logo */}
          <div className={styles.logo} onClick={() => navigate('/home')}>
            <div className={styles.logoIcon}>
              <span className={styles.logoGlyph}>O</span>
            </div>
            <span className={styles.logoText}>OneX</span>
          </div>

          {/* 应用菜单 */}
          <AppMenuPopover />

          {/* 首页按钮 */}
          <Button
            type="text"
            icon={<HomeOutlined />}
            className={`${styles.homeBtn} ${isHomePage ? styles.active : ''}`}
            onClick={() => navigate('/home')}
          >
            {t('首页')}
          </Button>

          {/* 文档中心按钮 */}
          <Button
            type="text"
            icon={<ReadOutlined />}
            className={`${styles.homeBtn} ${isDocsPage ? styles.active : ''}`}
            onClick={() => navigate('/docs')}
          >
            {t('文档中心')}
          </Button>

          {/* 费用按钮 */}
          <Button
            type="text"
            icon={<DollarOutlined />}
            className={`${styles.homeBtn} ${isBillingPage ? styles.active : ''}`}
            onClick={() => navigate('/billing')}
          >
            {t('费用')}
          </Button>

          {/* 支持按钮 */}
          <Button
            type="text"
            icon={<CustomerServiceOutlined />}
            className={`${styles.homeBtn} ${isSupportPage ? styles.active : ''}`}
            onClick={() => window.open('https://applink.larksuite.com/T92lazNtZ4SO', '_blank')}
          >
            {t('支持')}
          </Button>
        </div>

        <div className={styles.headerRight}>
          {/* 环境切换 */}
          <EnvironmentSwitcher />

          {/* 主题切换 */}
          <ThemeSwitcher />

          {/* 语言切换 */}
          <LanguageSwitcher />

          {/* 分隔线 */}
          <div className={styles.divider} />

          {/* 用户信息 */}
          <Dropdown
            menu={{ items: userMenuItems, onClick: handleUserMenuClick }}
            placement="bottomRight"
          >
            <div className={styles.userInfo}>
              <Avatar size="small" src={user?.avatar} icon={!user?.avatar && <UserOutlined />} />
              <span className={styles.userName}>{user?.name || 'User'}</span>
            </div>
          </Dropdown>
        </div>
      </Header>

      <Content className={`${styles.content} ${isSubAppPage ? styles.subAppContent : ''}`}>
        <PageTransition type="fade" duration={300}>
          <Outlet />
        </PageTransition>
      </Content>

      <Footer className={styles.footer}>
        <div className={styles.footerContent}>
          <span className={styles.copyright}>© {new Date().getFullYear()} OneX</span>
          <span className={styles.footerDivider}>·</span>
          <span className={styles.version}>v1.0.0</span>
        </div>
      </Footer>
    </Layout>
  );
}
