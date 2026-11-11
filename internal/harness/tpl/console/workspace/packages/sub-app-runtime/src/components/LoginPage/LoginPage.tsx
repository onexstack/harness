import { useState } from 'react';
import { Form, Input, Button, Card, App as AntApp } from 'antd';
import { UserOutlined, LockOutlined } from '@ant-design/icons';
import { useAuth } from '@nexus/auth';
import { useAppConfig } from '../../hooks/useAppConfig';
import styles from './styles.module.scss';

interface LoginFormData {
  username: string;
  password: string;
}

/**
 * 默认登录页
 *
 * 仅在独立运行模式下使用，微前端模式下登录由主应用处理
 */
export function LoginPage() {
  const [loading, setLoading] = useState(false);
  const { login } = useAuth();
  const { message } = AntApp.useApp();
  const config = useAppConfig();

  const handleSubmit = async (values: LoginFormData) => {
    setLoading(true);
    try {
      const result = await login(values.username, values.password);
      if (result.success) {
        message.success('登录成功');
      }
    } catch (error) {
      console.error('Login failed:', error);
    } finally {
      setLoading(false);
    }
  };

  return (
    <div className={styles.container}>
      <Card className={styles.card}>
        <div className={styles.header}>
          <div className={styles.logo}>
            <span className={styles.logoIcon}>{config.name.substring(0, 1).toUpperCase()}</span>
          </div>
          <h1 className={styles.title}>{config.name}</h1>
          <p className={styles.subtitle}>请登录以继续</p>
        </div>

        <Form<LoginFormData> name="login" onFinish={handleSubmit} autoComplete="off" size="large">
          <Form.Item name="username" rules={[{ required: true, message: '请输入用户名' }]}>
            <Input prefix={<UserOutlined />} placeholder="用户名" autoComplete="username" />
          </Form.Item>

          <Form.Item name="password" rules={[{ required: true, message: '请输入密码' }]}>
            <Input.Password
              prefix={<LockOutlined />}
              placeholder="密码"
              autoComplete="current-password"
            />
          </Form.Item>

          <Form.Item>
            <Button type="primary" htmlType="submit" loading={loading} block>
              登录
            </Button>
          </Form.Item>
        </Form>
      </Card>
    </div>
  );
}

export default LoginPage;
