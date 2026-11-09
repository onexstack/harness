import { type FC, useState } from 'react';
import { useNavigate, useLocation } from 'react-router';
import { Form, Input, Button, App, Card } from 'antd';
import { UserOutlined, LockOutlined } from '@ant-design/icons';
import { useAuth } from '@nexus/auth';
import styles from './styles.module.scss';

interface LoginFormValues {
  username: string;
  password: string;
}

/**
 * 登录页面
 *
 * 仅在独立运行模式下使用
 * 微前端模式下登录由主应用处理
 */
export const LoginPage: FC = () => {
  const [loading, setLoading] = useState(false);
  const navigate = useNavigate();
  const location = useLocation();
  const { message: messageApi } = App.useApp();
  const { login } = useAuth();

  // 获取登录后要跳转的路径
  const from = (location.state as { from?: string })?.from || '/dashboard';

  const handleLogin = async (values: LoginFormValues) => {
    setLoading(true);

    try {
      const result = await login(values.username, values.password);

      if (result.success) {
        messageApi.success('登录成功');
        navigate(from, { replace: true });
      }
    } catch (_error) {
      // 错误已在 authConfig.onAuthError 中处理
      console.error(_error);
    } finally {
      setLoading(false);
    }
  };

  return (
    <div className={styles.loginPage}>
      <Card className={styles.loginCard}>
        <div className={styles.header}>
          <h1 className={styles.title}>__PASCAL_NAME__</h1>
          <p className={styles.subtitle}>登录以继续</p>
        </div>

        <Form
          name="login"
          className={styles.form}
          initialValues={{ remember: true }}
          onFinish={handleLogin}
          size="large"
          autoComplete="off"
        >
          <Form.Item name="username" rules={[{ required: true, message: '请输入用户名' }]}>
            <Input prefix={<UserOutlined />} placeholder="用户名" />
          </Form.Item>

          <Form.Item name="password" rules={[{ required: true, message: '请输入密码' }]}>
            <Input.Password prefix={<LockOutlined />} placeholder="密码" />
          </Form.Item>

          <Form.Item>
            <Button type="primary" htmlType="submit" block loading={loading}>
              登录
            </Button>
          </Form.Item>
        </Form>

        <div className={styles.footer}>
          <p className={styles.hint}>独立运行模式 - 请使用后端配置的账号登录</p>
        </div>
      </Card>
    </div>
  );
};

export default LoginPage;
