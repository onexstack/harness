import { type FC, useState } from 'react';
import { useNavigate, useLocation } from 'react-router';
import { Form, Input, Button, App } from 'antd';
import { UserOutlined, LockOutlined } from '@ant-design/icons';
import { useTranslation } from 'react-i18next';
import { useUserStore } from '@/store/user';
import styles from './styles.module.scss';

interface LoginFormValues {
  username: string;
  password: string;
  remember: boolean;
}

// 模拟用户数据
const MOCK_USERS: Record<
  string,
  {
    password: string;
    user: { id: string; name: string; email: string; avatar: string; roles: string[] };
  }
> = {
  admin: {
    password: 'admin123',
    user: {
      id: '1',
      name: 'Admin',
      email: 'admin@nexus.com',
      avatar: 'https://api.dicebear.com/7.x/avataaars/svg?seed=admin',
      roles: ['admin'],
    },
  },
  user: {
    password: 'user123',
    user: {
      id: '2',
      name: 'User',
      email: 'user@nexus.com',
      avatar: 'https://api.dicebear.com/7.x/avataaars/svg?seed=user',
      roles: ['user'],
    },
  },
};

export const LoginPage: FC = () => {
  const [loading, setLoading] = useState(false);
  const navigate = useNavigate();
  const location = useLocation();
  const { t } = useTranslation();
  const { message: messageApi } = App.useApp();
  const { setUser, setToken } = useUserStore();

  const from = (location.state as { from?: string })?.from || '/home';

  const handleLogin = async (values: LoginFormValues) => {
    setLoading(true);

    // 模拟登录延迟
    await new Promise(resolve => setTimeout(resolve, 1000));

    const mockUser = MOCK_USERS[values.username];
    if (mockUser && mockUser.password === values.password) {
      // 登录成功
      const token = `mock-token-${Date.now()}`;
      setToken(token);
      setUser(mockUser.user);
      messageApi.success(t('登录成功'));
      navigate(from, { replace: true });
    } else {
      messageApi.error(t('用户名或密码错误'));
    }

    setLoading(false);
  };

  return (
    <div className={styles.loginPage}>
      {/* 左侧动画区域 */}
      <div className={styles.leftPanel}>
        <div className={styles.animationContainer}>
          {/* 流动渐变背景 */}
          <div className={styles.gradientBg} />

          {/* 几何图形动画 */}
          <div className={styles.shapes}>
            <div className={styles.shape1} />
            <div className={styles.shape2} />
            <div className={styles.shape3} />
            <div className={styles.shape4} />
            <div className={styles.shape5} />
          </div>

          {/* 网格动画 */}
          <div className={styles.grid}>
            {Array.from({ length: 20 }).map((_, i) => (
              <div key={i} className={styles.gridLine} style={{ animationDelay: `${i * 0.1}s` }} />
            ))}
          </div>

          {/* 粒子效果 */}
          <div className={styles.particles}>
            {Array.from({ length: 30 }).map((_, i) => (
              <div
                key={i}
                className={styles.particle}
                style={{
                  left: `${Math.random() * 100}%`,
                  top: `${Math.random() * 100}%`,
                  animationDelay: `${Math.random() * 5}s`,
                  animationDuration: `${3 + Math.random() * 4}s`,
                }}
              />
            ))}
          </div>

          {/* 品牌信息 */}
          <div className={styles.brandContent}>
            <div className={styles.logoIcon}>
              <svg viewBox="0 0 100 100" fill="none" xmlns="http://www.w3.org/2000/svg">
                <circle
                  cx="50"
                  cy="50"
                  r="45"
                  stroke="currentColor"
                  strokeWidth="2"
                  opacity="0.3"
                />
                <circle
                  cx="50"
                  cy="50"
                  r="30"
                  stroke="currentColor"
                  strokeWidth="2"
                  opacity="0.5"
                />
                <circle cx="50" cy="50" r="15" fill="currentColor" />
                <path d="M50 5 L50 20" stroke="currentColor" strokeWidth="2" opacity="0.7" />
                <path d="M50 80 L50 95" stroke="currentColor" strokeWidth="2" opacity="0.7" />
                <path d="M5 50 L20 50" stroke="currentColor" strokeWidth="2" opacity="0.7" />
                <path d="M80 50 L95 50" stroke="currentColor" strokeWidth="2" opacity="0.7" />
              </svg>
            </div>
            <h1 className={styles.brandTitle}>OneX</h1>
            <p className={styles.brandSlogan}>让交付更快，让故障更少</p>
            {/* <div className={styles.features}>
              <div className={styles.featureItem}>
                <span className={styles.featureIcon}>🚀</span>
                <span>{t('高性能微前端架构')}</span>
              </div>
              <div className={styles.featureItem}>
                <span className={styles.featureIcon}>🔧</span>
                <span>{t('灵活的应用管理')}</span>
              </div>
              <div className={styles.featureItem}>
                <span className={styles.featureIcon}>🎨</span>
                <span>{t('现代化 UI 设计')}</span>
              </div>
            </div> */}
          </div>
        </div>
      </div>

      {/* 右侧登录区域 */}
      <div className={styles.rightPanel}>
        <div className={styles.loginContainer}>
          <div className={styles.loginHeader}>
            <h2 className={styles.loginTitle}>{t('欢迎回来')}</h2>
            <p className={styles.loginSubtitle}>{t('登录以继续使用 OneX 平台')}</p>
          </div>

          <Form
            name="login"
            className={styles.loginForm}
            initialValues={{ remember: true }}
            onFinish={handleLogin}
            size="large"
            autoComplete="off"
          >
            <Form.Item name="username" rules={[{ required: true, message: t('请输入用户名') }]}>
              <Input
                prefix={<UserOutlined className={styles.inputIcon} />}
                placeholder={t('用户名')}
                className={styles.input}
              />
            </Form.Item>

            <Form.Item name="password" rules={[{ required: true, message: t('请输入密码') }]}>
              <Input.Password
                prefix={<LockOutlined className={styles.inputIcon} />}
                placeholder={t('密码')}
                className={styles.input}
              />
            </Form.Item>

            {/* <Form.Item>
              <div className={styles.formOptions}>
                <Form.Item name="remember" valuePropName="checked" noStyle>
                  <Checkbox>{t('记住我')}</Checkbox>
                </Form.Item>
                <a className={styles.forgotLink} href="#">
                  {t('忘记密码')}?
                </a>
              </div>
            </Form.Item> */}

            <Form.Item>
              <Button
                type="primary"
                htmlType="submit"
                className={styles.loginButton}
                loading={loading}
                block
              >
                {t('登录')}
              </Button>
            </Form.Item>
          </Form>

          {/* <div className={styles.divider}>
            <span>{t('或使用以下方式登录')}</span>
          </div> */}

          {/* <div className={styles.socialLogin}>
            <Button
              icon={<GithubOutlined />}
              className={styles.socialButton}
              onClick={() => messageApi.info(t('功能开发中'))}
            >
              GitHub
            </Button>
            <Button
              icon={<GoogleOutlined />}
              className={styles.socialButton}
              onClick={() => messageApi.info(t('功能开发中'))}
            >
              Google
            </Button>
          </div> */}

          <div className={styles.demoHint}>
            <p>{t('演示账号')}:</p>
            <code>admin / admin123</code>
            <span className={styles.hintOr}>{t('或')}</span>
            <code>user / user123</code>
          </div>
        </div>
      </div>
    </div>
  );
};

export default LoginPage;
