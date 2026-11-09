import { useState, useEffect, type FC, type ReactNode } from 'react';
import { useNavigate, useLocation } from 'react-router';
import { Popover, Input, Tooltip } from 'antd';
import {
  AppstoreOutlined,
  SearchOutlined,
  StarOutlined,
  StarFilled,
  LockOutlined,
  ToolOutlined,
} from '@ant-design/icons';
import { useAllSubApps, useFavoriteApps, type SubAppConfig } from '@/hooks/useSubAppConfig';
import styles from './styles.module.scss';

interface AppCardProps {
  app: SubAppConfig;
  isActive: boolean;
  isFavorite: boolean;
  onClick: () => void;
  onToggleFavorite: (e: React.MouseEvent) => void;
}

// 获取状态提示信息
const getStatusTooltip = (status: SubAppConfig['status']): ReactNode => {
  switch (status) {
    case 'noPermission':
      return (
        <div className={styles.statusTooltip}>
          <LockOutlined style={{ marginRight: 6 }} />
          <span>暂无权限访问，请在 Lark 提交「权限申请」工单</span>
        </div>
      );
    case 'developing':
      return (
        <div className={styles.statusTooltip}>
          <ToolOutlined style={{ marginRight: 6 }} />
          <span>功能正在开发中，敬请期待</span>
        </div>
      );
    default:
      return null;
  }
};

// 获取状态样式类名
const getStatusClassName = (status: SubAppConfig['status']): string => {
  switch (status) {
    case 'noPermission':
      return styles.noPermission;
    case 'developing':
      return styles.developing;
    default:
      return '';
  }
};

const AppCard: FC<AppCardProps> = ({ app, isActive, isFavorite, onClick, onToggleFavorite }) => {
  const status = app.status || 'available';
  const isDisabled = status === 'noPermission' || status === 'developing';
  const statusClassName = getStatusClassName(status);
  const statusTooltip = getStatusTooltip(status);

  const handleClick = () => {
    if (!isDisabled) {
      onClick();
    }
  };

  const handleToggleFavorite = (e: React.MouseEvent) => {
    e.stopPropagation();
    // 即使是禁用状态，也允许收藏
    onToggleFavorite(e);
  };

  const cardContent = (
    <div
      className={`${styles.appCard} ${isActive ? styles.active : ''} ${statusClassName}`}
      onClick={handleClick}
    >
      <div className={styles.appInfo}>
        <div className={styles.appTitleRow}>
          <div className={styles.appTitle}>{app.title}</div>
          {status === 'noPermission' && <LockOutlined className={styles.statusIcon} />}
          {status === 'developing' && <ToolOutlined className={styles.statusIcon} />}
        </div>
        {app.description && <div className={styles.appDesc}>{app.description}</div>}
      </div>
      <Tooltip title={isFavorite ? '取消收藏' : '添加收藏'}>
        <div
          className={`${styles.favoriteBtn} ${isFavorite ? styles.favorited : ''}`}
          onClick={handleToggleFavorite}
        >
          {isFavorite ? <StarFilled /> : <StarOutlined />}
        </div>
      </Tooltip>
    </div>
  );

  // 如果有状态提示，包裹 Tooltip
  if (statusTooltip) {
    return (
      <Tooltip title={statusTooltip} placement="top">
        {cardContent}
      </Tooltip>
    );
  }

  return cardContent;
};

interface AppMenuContentProps {
  onClose: () => void;
}

const AppMenuContent: FC<AppMenuContentProps> = ({ onClose }) => {
  const [searchKeyword, setSearchKeyword] = useState('');
  const [activeCategory, setActiveCategory] = useState<string>('favorites');
  const { categories, groupedByCategory, filteredApps } = useAllSubApps(searchKeyword);
  const { favoriteAppConfigs, favoritesByCategory, toggleFavorite, isFavorite } = useFavoriteApps();
  const navigate = useNavigate();
  const location = useLocation();

  // 初始化时选中"我的收藏"分类，如果没有收藏则选"所有产品"
  useEffect(() => {
    // 如果当前选中的是收藏分类，不需要额外处理
    if (activeCategory === 'favorites') return;

    if (!activeCategory || !groupedByCategory[activeCategory]) {
      if (groupedByCategory['all']) {
        setActiveCategory('all');
      } else if (categories.length > 0) {
        const firstCategoryWithApps = categories.find(cat => groupedByCategory[cat.key]);
        if (firstCategoryWithApps) {
          setActiveCategory(firstCategoryWithApps.key);
        }
      }
    }
  }, [categories, groupedByCategory, activeCategory]);

  // 搜索时重置分类选择
  useEffect(() => {
    if (searchKeyword) {
      const firstCategoryWithApps = categories.find(cat => groupedByCategory[cat.key]);
      if (firstCategoryWithApps) {
        setActiveCategory(firstCategoryWithApps.key);
      }
    }
  }, [searchKeyword, categories, groupedByCategory]);

  const handleAppClick = (app: SubAppConfig) => {
    navigate(`/app/${app.name}`);
    onClose();
  };

  const handleToggleFavorite = (e: React.MouseEvent, appName: string) => {
    e.stopPropagation(); // 阻止触发卡片点击
    toggleFavorite(appName);
  };

  const isAppActive = (appName: string) => {
    return location.pathname.startsWith(`/app/${appName}`);
  };

  const currentCategory = groupedByCategory[activeCategory];

  return (
    <div className={styles.menuContent}>
      {/* 搜索栏 */}
      <div className={styles.searchWrapper}>
        <Input
          placeholder="搜索应用..."
          prefix={<SearchOutlined className={styles.searchIcon} />}
          value={searchKeyword}
          onChange={e => setSearchKeyword(e.target.value)}
          allowClear
          className={styles.searchInput}
        />
      </div>

      {filteredApps.length === 0 && activeCategory !== 'favorites' ? (
        <div className={styles.emptyState}>
          <span className={styles.emptyIcon}>🔍</span>
          <span>未找到相关应用</span>
        </div>
      ) : (
        <div className={styles.menuBody}>
          {/* 左侧一级分类 */}
          <div className={styles.categoryList}>
            {/* 我的收藏 - 置顶显示 */}
            <div
              className={`${styles.categoryItem} ${styles.favoritesCategory} ${activeCategory === 'favorites' ? styles.active : ''}`}
              onMouseEnter={() => setActiveCategory('favorites')}
            >
              <StarFilled className={styles.favoritesIcon} />
              <span className={styles.categoryLabel}>我的收藏</span>
              {favoriteAppConfigs.length > 0 && (
                <span className={styles.categoryCount}>{favoriteAppConfigs.length}</span>
              )}
            </div>

            <div className={styles.categoryDivider} />

            {categories.map(cat => {
              const hasApps = !!groupedByCategory[cat.key];
              if (!hasApps) return null;

              return (
                <div
                  key={cat.key}
                  className={`${styles.categoryItem} ${activeCategory === cat.key ? styles.active : ''}`}
                  onMouseEnter={() => setActiveCategory(cat.key)}
                >
                  <span className={styles.categoryLabel}>{cat.label}</span>
                </div>
              );
            })}
          </div>

          {/* 右侧二级分类及应用 */}
          <div className={styles.appPanel}>
            {/* 我的收藏内容 */}
            {activeCategory === 'favorites' && (
              <>
                {favoriteAppConfigs.length === 0 ? (
                  <div className={styles.emptyFavorites}>
                    <StarOutlined className={styles.emptyFavoritesIcon} />
                    <span className={styles.emptyFavoritesText}>暂无收藏应用</span>
                    <span className={styles.emptyFavoritesHint}>
                      鼠标移到应用卡片上，点击 ⭐ 图标即可添加收藏
                    </span>
                  </div>
                ) : (
                  favoritesByCategory.map(category => (
                    <div key={category.key} className={styles.subCategory}>
                      <div className={styles.subCategoryLabel}>{category.label}</div>
                      <div className={styles.appGrid}>
                        {category.apps.map(app => (
                          <AppCard
                            key={app.name}
                            app={app}
                            isActive={isAppActive(app.name)}
                            isFavorite={true}
                            onClick={() => handleAppClick(app)}
                            onToggleFavorite={e => handleToggleFavorite(e, app.name)}
                          />
                        ))}
                      </div>
                    </div>
                  ))
                )}
              </>
            )}

            {/* 其他分类内容 */}
            {activeCategory !== 'favorites' &&
              currentCategory?.subCategories.map(subCat => (
                <div key={subCat.key} className={styles.subCategory}>
                  <div className={styles.subCategoryLabel}>{subCat.label}</div>
                  <div className={styles.appGrid}>
                    {subCat.apps.map(app => (
                      <AppCard
                        key={app.name}
                        app={app}
                        isActive={isAppActive(app.name)}
                        isFavorite={isFavorite(app.name)}
                        onClick={() => handleAppClick(app)}
                        onToggleFavorite={e => handleToggleFavorite(e, app.name)}
                      />
                    ))}
                  </div>
                </div>
              ))}
          </div>
        </div>
      )}
    </div>
  );
};

export const AppMenuPopover: FC = () => {
  const [open, setOpen] = useState(false);

  return (
    <Popover
      content={<AppMenuContent onClose={() => setOpen(false)} />}
      trigger={['click', 'hover']}
      placement="bottomLeft"
      open={open}
      onOpenChange={setOpen}
      overlayClassName={styles.popoverOverlay}
      arrow={false}
    >
      <div className={styles.menuTrigger}>
        <AppstoreOutlined className={styles.menuIcon} />
        <span className={styles.menuText}>应用</span>
      </div>
    </Popover>
  );
};

export default AppMenuPopover;
