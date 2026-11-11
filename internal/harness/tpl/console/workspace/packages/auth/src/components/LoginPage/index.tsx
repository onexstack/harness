/**
 * LoginPage - 可复用的登录页面组件
 */

import { type FC, useState } from 'react';
import { Form, Input, Button, Divider, App } from 'antd';
import { UserOutlined, LockOutlined, SafetyOutlined } from '@ant-design/icons';
import { clsx } from 'clsx';
import { useAuth } from '../../hooks/useAuth';
import type { LoginPageProps, AuthError } from '../../types';
import styles from './styles.module.scss';

/**
 * LoginPage 组件
 *
 * 可复用的登录页面，支持 LDAP 和 OIDC 两种登录方式
 *
 * @example
 * ```tsx
 * // 基本用法
 * <LoginPage
 *   title="Welcome"
 *   subtitle="Sign in to continue"
 *   onSuccess={() => navigate('/dashboard')}
 * />
 *
 * // 同时显示 LDAP 和 OIDC 登录
 * <LoginPage
 *   showLdapLogin={true}
 *   showOidcLogin={true}
 *   oidcButtonText="Login with SSO"
 *   onSuccess={(user) => console.log('Logged in:', user)}
 * />
 *
 * // 自定义外观
 * <LoginPage
 *   title="My App"
 *   logo={<MyLogo />}
 *   backgroundContent={<AnimatedBackground />}
 *   footer={<div>© 2024 My Company</div>}
 * />
 * ```
 */
export const LoginPage: FC<LoginPageProps> = ({
  title = 'Welcome Back',
  subtitle = 'Sign in to continue',
  logo,
  showLdapLogin = true,
  showOidcLogin = false,
  oidcButtonText = 'Sign in with SSO',
  oidcButtonIcon = <SafetyOutlined />,
  onSuccess,
  onError,
  backgroundContent,
  footer,
  className,
}) => {
  const [loading, setLoading] = useState(false);
  const [oidcLoading, setOidcLoading] = useState(false);
  const { login, loginWithOidc } = useAuth();
  const { message: messageApi } = App.useApp();

  // LDAP 登录处理
  const handleLdapLogin = async (values: { username: string; password: string }) => {
    setLoading(true);

    try {
      const result = await login(values.username, values.password);

      if (result.success && result.user) {
        messageApi.success('Login successful');
        onSuccess?.(result.user);
      } else {
        const error = result.error || { code: 'LOGIN_FAILED', message: 'Login failed' };
        messageApi.error(error.message);
        onError?.(error);
      }
    } catch (err) {
      const error: AuthError = {
        code: 'UNKNOWN_ERROR',
        message: err instanceof Error ? err.message : 'An error occurred',
      };
      messageApi.error(error.message);
      onError?.(error);
    } finally {
      setLoading(false);
    }
  };

  // OIDC 登录处理
  const handleOidcLogin = async () => {
    setOidcLoading(true);

    try {
      await loginWithOidc();
      // 如果没有重定向，说明出错了
    } catch (err) {
      const error: AuthError = {
        code: 'OIDC_ERROR',
        message: err instanceof Error ? err.message : 'SSO login failed',
      };
      messageApi.error(error.message);
      onError?.(error);
      setOidcLoading(false);
    }
  };

  return (
    <div className={clsx(styles.loginPage, className)}>
      {/* 背景内容 */}
      {backgroundContent && <div className={styles.background}>{backgroundContent}</div>}

      {/* 登录容器 */}
      <div className={styles.loginContainer}>
        {/* Logo */}
        {logo && <div className={styles.logo}>{logo}</div>}

        {/* 标题 */}
        <h1 className={styles.title}>{title}</h1>
        {subtitle && <p className={styles.subtitle}>{subtitle}</p>}

        {/* LDAP 登录表单 */}
        {showLdapLogin && (
          <Form
            name="login"
            className={styles.form}
            onFinish={handleLdapLogin}
            size="large"
            autoComplete="off"
          >
            <Form.Item
              name="username"
              rules={[{ required: true, message: 'Please enter username' }]}
            >
              <Input
                prefix={<UserOutlined className={styles.inputIcon} />}
                placeholder="Username"
                className={styles.input}
              />
            </Form.Item>

            <Form.Item
              name="password"
              rules={[{ required: true, message: 'Please enter password' }]}
            >
              <Input.Password
                prefix={<LockOutlined className={styles.inputIcon} />}
                placeholder="Password"
                className={styles.input}
              />
            </Form.Item>

            <Form.Item>
              <Button
                type="primary"
                htmlType="submit"
                block
                loading={loading}
                className={styles.loginButton}
              >
                Sign In
              </Button>
            </Form.Item>
          </Form>
        )}

        {/* 分隔线 */}
        {showLdapLogin && showOidcLogin && (
          <Divider className={styles.divider}>
            <span>or</span>
          </Divider>
        )}

        {/* OIDC 登录按钮 */}
        {showOidcLogin && (
          <Button
            block
            size="large"
            icon={oidcButtonIcon}
            loading={oidcLoading}
            onClick={handleOidcLogin}
            className={styles.oidcButton}
          >
            {oidcButtonText}
          </Button>
        )}

        {/* 底部内容 */}
        {footer && <div className={styles.footer}>{footer}</div>}
      </div>
    </div>
  );
};

export default LoginPage;
