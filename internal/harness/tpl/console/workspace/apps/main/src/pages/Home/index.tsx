import { Card, Row, Col, Statistic, Empty, Tooltip, Badge } from 'antd';
import {
  UserOutlined,
  AppstoreOutlined,
  FileOutlined,
  RiseOutlined,
  StarFilled,
  RightOutlined,
} from '@ant-design/icons';
import { useTranslation } from 'react-i18next';
import { useNavigate } from 'react-router';
import { PageCard } from '@nexus/ui';
import { useAllSubApps, useFavoriteApps } from '@/hooks/useSubAppConfig';
import styles from './styles.module.scss';

export default function HomePage() {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const { allApps } = useAllSubApps();
  const { favoriteAppConfigs, isFavorite, toggleFavorite } = useFavoriteApps();

  // 获取可用的热门应用（取前8个可用的应用）
  const hotApps = allApps
    .filter(app => app.status !== 'noPermission' && app.status !== 'developing')
    .slice(0, 8);

  // 展示的快捷应用：优先展示收藏的，否则展示热门应用
  const quickApps = favoriteAppConfigs.length > 0 ? favoriteAppConfigs.slice(0, 8) : hotApps;

  const handleAppClick = (appName: string, embedMode?: string) => {
    if (embedMode === 'newTab') {
      const app = allApps.find(a => a.name === appName);
      if (app) {
        window.open(app.url, '_blank');
      }
    } else {
      navigate(`/app/${appName}`);
    }
  };

  return (
    <div className={styles.homePage}>
      {/* 应用快捷入口栏 */}
      <PageCard
        title={
          <div className={styles.quickAccessHeader}>
            <span>{favoriteAppConfigs.length > 0 ? t('我的收藏') : t('热门应用')}</span>
            {favoriteAppConfigs.length > 0 && (
              <Badge count={favoriteAppConfigs.length} size="small" offset={[8, 0]} />
            )}
          </div>
        }
        extra={
          <a onClick={() => navigate('/apps')} className={styles.viewAll}>
            {t('查看全部')} <RightOutlined />
          </a>
        }
      >
        {quickApps.length > 0 ? (
          <div className={styles.quickAccessGrid}>
            {quickApps.map(app => (
              <div
                key={app.name}
                className={styles.appCard}
                onClick={() => handleAppClick(app.name, app.embedMode)}
              >
                <div className={styles.appIcon}>{app.icon}</div>
                <div className={styles.appInfo}>
                  <div className={styles.appTitle}>{app.title}</div>
                  <div className={styles.appDesc}>{app.description}</div>
                </div>
                <Tooltip title={isFavorite(app.name) ? t('取消收藏') : t('添加收藏')}>
                  <StarFilled
                    className={`${styles.favoriteIcon} ${isFavorite(app.name) ? styles.favorited : ''}`}
                    onClick={e => {
                      e.stopPropagation();
                      toggleFavorite(app.name);
                    }}
                  />
                </Tooltip>
              </div>
            ))}
          </div>
        ) : (
          <Empty description={t('暂无应用')} />
        )}
      </PageCard>

      <PageCard title={t('欢迎使用 OneX 平台')}>
        <Row gutter={[24, 24]}>
          <Col xs={24} sm={12} lg={6}>
            <Card>
              <Statistic
                title={t('用户数量')}
                value={1234}
                prefix={<UserOutlined />}
                valueStyle={{ color: '#1677ff' }}
              />
            </Card>
          </Col>
          <Col xs={24} sm={12} lg={6}>
            <Card>
              <Statistic
                title={t('应用数量')}
                value={allApps.length}
                prefix={<AppstoreOutlined />}
                valueStyle={{ color: '#52c41a' }}
              />
            </Card>
          </Col>
          <Col xs={24} sm={12} lg={6}>
            <Card>
              <Statistic
                title={t('文档数量')}
                value={89}
                prefix={<FileOutlined />}
                valueStyle={{ color: '#faad14' }}
              />
            </Card>
          </Col>
          <Col xs={24} sm={12} lg={6}>
            <Card>
              <Statistic
                title={t('访问量')}
                value={9876}
                prefix={<RiseOutlined />}
                valueStyle={{ color: '#ff4d4f' }}
              />
            </Card>
          </Col>
        </Row>
      </PageCard>

      <PageCard title={t('快速开始')} className={styles.quickStart}>
        <div className={styles.features}>
          <div className={styles.featureItem}>
            <h3>🚀 微前端架构</h3>
            <p>基于 Wujie 微前端框架，支持多应用独立开发部署</p>
          </div>
          <div className={styles.featureItem}>
            <h3>📦 Monorepo 管理</h3>
            <p>使用 pnpm workspace + Turborepo 进行高效的代码管理</p>
          </div>
          <div className={styles.featureItem}>
            <h3>⚡️ 快速构建</h3>
            <p>采用 Rsbuild 构建工具，极速的开发体验</p>
          </div>
          <div className={styles.featureItem}>
            <h3>🎨 统一设计</h3>
            <p>基于 Ant Design 的业务组件库，保证 UI 一致性</p>
          </div>
        </div>
      </PageCard>
    </div>
  );
}
