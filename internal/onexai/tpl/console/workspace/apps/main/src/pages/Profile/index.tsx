import { useState } from 'react';
import {
  Row,
  Col,
  Avatar,
  Typography,
  Form,
  Input,
  Button,
  Divider,
  Tag,
  Space,
  message,
  Tabs,
  List,
  Switch,
} from 'antd';
import {
  UserOutlined,
  MailOutlined,
  SafetyOutlined,
  EditOutlined,
  CameraOutlined,
  LockOutlined,
  BellOutlined,
  HistoryOutlined,
  CheckCircleOutlined,
} from '@ant-design/icons';
import { useTranslation } from 'react-i18next';
import { PageCard } from '@nexus/ui';
import { useUserStore } from '@/store/user';
import styles from './styles.module.scss';

const { Title, Text } = Typography;

export default function ProfilePage() {
  const { t } = useTranslation();
  const { user, setUser } = useUserStore();
  const [editMode, setEditMode] = useState(false);
  const [form] = Form.useForm();

  // 模拟登录历史
  const loginHistory = [
    {
      time: '2024-12-20 10:30:00',
      ip: '192.168.1.100',
      device: 'Chrome / macOS',
      status: 'success',
    },
    { time: '2024-12-19 15:45:00', ip: '192.168.1.101', device: 'Safari / iOS', status: 'success' },
    {
      time: '2024-12-18 09:20:00',
      ip: '192.168.1.102',
      device: 'Firefox / Windows',
      status: 'success',
    },
  ];

  const handleSaveProfile = (values: { name: string; email: string }) => {
    if (user) {
      setUser({ ...user, ...values });
      message.success(t('保存成功'));
      setEditMode(false);
    }
  };

  const handleAvatarUpload = () => {
    message.info(t('功能开发中'));
  };

  const tabItems = [
    {
      key: 'basic',
      label: (
        <span>
          <UserOutlined />
          {t('基本信息')}
        </span>
      ),
      children: (
        <div className={styles.tabContent}>
          <div className={styles.avatarSection}>
            <div className={styles.avatarWrapper}>
              <Avatar
                size={100}
                src={user?.avatar}
                icon={!user?.avatar && <UserOutlined />}
                className={styles.avatar}
              />
              <div className={styles.avatarOverlay} onClick={handleAvatarUpload}>
                <CameraOutlined />
              </div>
            </div>
            <div className={styles.userMeta}>
              <Title level={4} className={styles.userName}>
                {user?.name || 'User'}
              </Title>
              <Text type="secondary">{user?.email}</Text>
              <div className={styles.roles}>
                {user?.roles.map(role => (
                  <Tag key={role} color="blue">
                    {role}
                  </Tag>
                ))}
              </div>
            </div>
          </div>

          <Divider />

          {editMode ? (
            <Form
              form={form}
              layout="vertical"
              initialValues={{ name: user?.name, email: user?.email }}
              onFinish={handleSaveProfile}
            >
              <Row gutter={24}>
                <Col xs={24} md={12}>
                  <Form.Item
                    label={t('用户名')}
                    name="name"
                    rules={[{ required: true, message: t('请输入用户名') }]}
                  >
                    <Input prefix={<UserOutlined />} />
                  </Form.Item>
                </Col>
                <Col xs={24} md={12}>
                  <Form.Item
                    label={t('邮箱')}
                    name="email"
                    rules={[
                      { required: true, message: t('请输入邮箱') },
                      { type: 'email', message: t('邮箱格式不正确') },
                    ]}
                  >
                    <Input prefix={<MailOutlined />} />
                  </Form.Item>
                </Col>
              </Row>
              <Space>
                <Button type="primary" htmlType="submit">
                  {t('保存')}
                </Button>
                <Button onClick={() => setEditMode(false)}>{t('取消')}</Button>
              </Space>
            </Form>
          ) : (
            <div className={styles.infoList}>
              <div className={styles.infoItem}>
                <Text type="secondary">{t('用户名')}</Text>
                <Text strong>{user?.name}</Text>
              </div>
              <div className={styles.infoItem}>
                <Text type="secondary">{t('邮箱')}</Text>
                <Text strong>{user?.email}</Text>
              </div>
              <div className={styles.infoItem}>
                <Text type="secondary">{t('用户ID')}</Text>
                <Text copyable>{user?.id}</Text>
              </div>
              <Button type="primary" icon={<EditOutlined />} onClick={() => setEditMode(true)}>
                {t('编辑资料')}
              </Button>
            </div>
          )}
        </div>
      ),
    },
    {
      key: 'security',
      label: (
        <span>
          <SafetyOutlined />
          {t('安全设置')}
        </span>
      ),
      children: (
        <div className={styles.tabContent}>
          <List
            itemLayout="horizontal"
            dataSource={[
              {
                title: t('账户密码'),
                description: t('用于登录账户的密码，建议定期更换'),
                action: (
                  <Button icon={<LockOutlined />} onClick={() => message.info(t('功能开发中'))}>
                    {t('修改密码')}
                  </Button>
                ),
              },
              {
                title: t('两步验证'),
                description: t('开启后登录时需要进行二次验证，提升账户安全性'),
                action: <Switch disabled />,
              },
              {
                title: t('登录提醒'),
                description: t('当账户在新设备上登录时发送邮件通知'),
                action: <Switch defaultChecked />,
              },
            ]}
            renderItem={item => (
              <List.Item actions={[item.action]}>
                <List.Item.Meta title={item.title} description={item.description} />
              </List.Item>
            )}
          />
        </div>
      ),
    },
    {
      key: 'notification',
      label: (
        <span>
          <BellOutlined />
          {t('通知设置')}
        </span>
      ),
      children: (
        <div className={styles.tabContent}>
          <List
            itemLayout="horizontal"
            dataSource={[
              {
                title: t('系统通知'),
                description: t('接收系统公告和更新通知'),
                action: <Switch defaultChecked />,
              },
              {
                title: t('任务提醒'),
                description: t('接收任务相关的提醒通知'),
                action: <Switch defaultChecked />,
              },
              {
                title: t('邮件通知'),
                description: t('通过邮件接收重要通知'),
                action: <Switch />,
              },
            ]}
            renderItem={item => (
              <List.Item actions={[item.action]}>
                <List.Item.Meta title={item.title} description={item.description} />
              </List.Item>
            )}
          />
        </div>
      ),
    },
    {
      key: 'history',
      label: (
        <span>
          <HistoryOutlined />
          {t('登录历史')}
        </span>
      ),
      children: (
        <div className={styles.tabContent}>
          <List
            itemLayout="horizontal"
            dataSource={loginHistory}
            renderItem={item => (
              <List.Item>
                <List.Item.Meta
                  avatar={<CheckCircleOutlined style={{ fontSize: 24, color: '#52c41a' }} />}
                  title={
                    <Space>
                      <Text>{item.device}</Text>
                      <Tag color="green">{t('登录成功')}</Tag>
                    </Space>
                  }
                  description={
                    <Space split={<Divider type="vertical" />}>
                      <Text type="secondary">{item.time}</Text>
                      <Text type="secondary">IP: {item.ip}</Text>
                    </Space>
                  }
                />
              </List.Item>
            )}
          />
        </div>
      ),
    },
  ];

  return (
    <div className={styles.profilePage}>
      <PageCard title={t('个人中心')} subtitle={t('管理您的个人信息和账户设置')}>
        <Tabs items={tabItems} className={styles.tabs} />
      </PageCard>
    </div>
  );
}
