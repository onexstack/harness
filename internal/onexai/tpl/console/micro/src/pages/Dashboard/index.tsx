import { Card, Row, Col, Statistic, Typography, Space, Avatar } from 'antd';
import {
  DashboardOutlined,
  AppstoreOutlined,
  CheckCircleOutlined,
  ClockCircleOutlined,
  RiseOutlined,
  UserOutlined,
} from '@ant-design/icons';
import { useUser } from '@nexus/auth';
import { isInWujie } from '@nexus/app-config/wujie';
import { PageCard } from '@nexus/ui';
import styles from './styles.module.scss';

const { Title, Text } = Typography;

export default function DashboardPage() {
  const user = useUser();
  const inWujie = isInWujie();

  const stats = [
    {
      title: '总任务数',
      value: 128,
      icon: <AppstoreOutlined />,
      color: '#1677ff',
      suffix: '个',
    },
    {
      title: '已完成',
      value: 86,
      icon: <CheckCircleOutlined />,
      color: '#52c41a',
      suffix: '个',
    },
    {
      title: '进行中',
      value: 32,
      icon: <ClockCircleOutlined />,
      color: '#fa8c16',
      suffix: '个',
    },
    {
      title: '完成率',
      value: 67.2,
      icon: <RiseOutlined />,
      color: '#722ed1',
      suffix: '%',
    },
  ];

  const features = [
    {
      icon: <DashboardOutlined />,
      title: 'Dashboard',
      description: '数据概览与统计分析',
    },
    {
      icon: <AppstoreOutlined />,
      title: 'Demo',
      description: '功能演示与组件示例',
    },
  ];

  return (
    <PageCard
      title="__PASCAL_NAME__ Dashboard"
      subtitle="欢迎使用 __PASCAL_NAME__ 应用 - 数据概览与管理中心"
    >
      <div className={styles.container}>
        {/* 欢迎信息 */}
        {user && (
          <Card className={styles.welcomeCard}>
            <div className={styles.welcomeContent}>
              <Avatar
                size={64}
                icon={<UserOutlined />}
                src={user.avatar}
                className={styles.welcomeAvatar}
              />
              <div className={styles.welcomeText}>
                <Title level={4} className="mb-1">
                  👋 欢迎回来，{user.name}！
                </Title>
                <Text type="secondary">
                  {inWujie ? '您正在微前端模式下访问' : '您正在独立模式下访问'}
                  {user.email && ` · ${user.email}`}
                </Text>
              </div>
            </div>
          </Card>
        )}

        {/* 统计卡片 */}
        <Row gutter={[24, 24]} className="mt-6">
          {stats.map((stat) => (
            <Col xs={12} sm={12} md={6} key={stat.title}>
              <Card className={styles.statCard} hoverable>
                <div className={styles.statContent}>
                  <div
                    className={styles.statIcon}
                    style={{ backgroundColor: `${stat.color}15` }}
                  >
                    <span style={{ color: stat.color }}>{stat.icon}</span>
                  </div>
                  <Statistic
                    title={stat.title}
                    value={stat.value}
                    suffix={stat.suffix}
                    valueStyle={{ color: stat.color }}
                  />
                </div>
              </Card>
            </Col>
          ))}
        </Row>

        {/* 功能介绍 */}
        <Card title="功能模块" className="mt-6">
          <Row gutter={[24, 24]}>
            {features.map((feature) => (
              <Col xs={24} sm={12} key={feature.title}>
                <div className={styles.featureItem}>
                  <div className={styles.featureIcon}>{feature.icon}</div>
                  <div>
                    <Title level={5}>{feature.title}</Title>
                    <Text type="secondary">{feature.description}</Text>
                  </div>
                </div>
              </Col>
            ))}
          </Row>
        </Card>

        {/* 快速入门 */}
        <Card title="快速入门" className="mt-6">
          <Space direction="vertical" size="middle" className="w-full">
            <div className={styles.guideItem}>
              <RiseOutlined className={styles.guideIcon} />
              <div>
                <Title level={5} className="mb-1">
                  1. 了解项目结构
                </Title>
                <Text type="secondary">
                  查看 src 目录下的 pages、layouts、components、auth 等文件夹
                </Text>
              </div>
            </div>
            <div className={styles.guideItem}>
              <RiseOutlined className={styles.guideIcon} />
              <div>
                <Title level={5} className="mb-1">
                  2. 配置认证接口
                </Title>
                <Text type="secondary">
                  修改 src/auth/config.ts 中的后端认证接口地址
                </Text>
              </div>
            </div>
            <div className={styles.guideItem}>
              <RiseOutlined className={styles.guideIcon} />
              <div>
                <Title level={5} className="mb-1">
                  3. 添加新页面
                </Title>
                <Text type="secondary">
                  在 pages 目录下创建新页面，并在 routes/config.ts 中配置路由
                </Text>
              </div>
            </div>
            <div className={styles.guideItem}>
              <RiseOutlined className={styles.guideIcon} />
              <div>
                <Title level={5} className="mb-1">
                  4. 扩展菜单
                </Title>
                <Text type="secondary">
                  在 layouts/SubAppLayout/index.tsx 中添加新的菜单项
                </Text>
              </div>
            </div>
          </Space>
        </Card>
      </div>
    </PageCard>
  );
}
