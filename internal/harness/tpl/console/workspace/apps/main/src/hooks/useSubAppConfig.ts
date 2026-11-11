import { useState, useEffect, useMemo } from 'react';
import { useFavoritesStore } from '@/store/favorites';

/** 应用状态 */
export type AppStatus = 'available' | 'noPermission' | 'developing';

export interface SubAppConfig {
  name: string;
  url: string;
  title: string;
  icon: string;
  category: string; // 一级分类 key
  subCategory: string; // 二级分类 key
  description?: string;
  /** 嵌入模式：wujie（默认）、iframe（纯 iframe 嵌入）或 newTab（新标签页打开） */
  embedMode?: 'wujie' | 'iframe' | 'newTab';
  /** 应用状态：available（可用，默认）、noPermission（无权限）、developing（开发中） */
  status?: AppStatus;
}

export interface SubCategory {
  key: string;
  label: string;
  apps: SubAppConfig[];
}

export interface Category {
  key: string;
  label: string;
  icon: string;
  subCategories: SubCategory[];
}

// 一级分类配置（order 越小越靠前）
const categoryConfig: Record<string, { label: string; icon: string; order: number }> = {
  all: { label: '所有产品', icon: '📋', order: 0 },
  platform: { label: '平台管理', icon: '🏢', order: 10 },
  container: { label: '容器管理', icon: '🐳', order: 20 },
  ops: { label: '运维', icon: '🛠️', order: 30 },
  middleware: { label: '中间件', icon: '🔗', order: 40 },
  database: { label: '数据库', icon: '💾', order: 50 },
  aiMachineLearning: { label: '人工智能与机器学习', icon: '🤖', order: 55 },
  network: { label: '网络', icon: '🌐', order: 60 },
  security: { label: '安全', icon: '🔒', order: 70 },
  cloudManagement: { label: '云管理与治理', icon: '☁️', order: 80 },
  bigdata: { label: '大数据计算', icon: '💻', order: 85 },
  test: { label: '测试', icon: '🧪', order: 90 },
};

// 二级分类配置（order 越小越靠前）
const subCategoryConfig: Record<string, { label: string; order: number }> = {
  // 平台管理
  auth: { label: '认证授权', order: 10 },
  app: { label: '应用管理', order: 20 },
  config: { label: '配置中心', order: 30 },
  // 容器管理
  container: { label: '容器管理', order: 10 },
  observability: { label: '云原生可观测', order: 20 },
  // 中间件
  middleware: { label: '中间件', order: 10 },
  // 数据库
  databaseManagement: { label: '数据库管理工具', order: 10 },
  aiPlatform: { label: '人工智能平台', order: 10 },
  // 网络
  network: { label: '网络', order: 10 },
  // 运维
  ops: { label: '运维', order: 10 },
  // 安全
  security: { label: '安全', order: 10 },
  cloudManagement: { label: '云管理', order: 10 },
  // 大数据
  bigdata: { label: '大数据计算', order: 10 },
  // 测试
  test: { label: '测试', order: 10 },
};

// 子应用配置（实际项目中可以从后端获取）
const subAppConfigs: SubAppConfig[] = [];

/**
 * 获取单个子应用配置的 Hook
 */
export function useSubAppConfig(appName: string | undefined) {
  const [config, setConfig] = useState<SubAppConfig | null>(null);
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    if (!appName) {
      setConfig(null);
      setLoading(false);
      return;
    }

    // 模拟异步加载配置
    const timer = setTimeout(() => {
      const appConfig = subAppConfigs.find(app => app.name === appName);
      setConfig(appConfig || null);
      setLoading(false);
    }, 100);

    return () => clearTimeout(timer);
  }, [appName]);

  return { config, loading };
}

/**
 * 获取所有子应用配置（按一级分类和二级分类分组）
 */
export function useAllSubApps(searchKeyword?: string) {
  const filteredApps = useMemo(() => {
    if (!searchKeyword?.trim()) {
      return subAppConfigs;
    }

    const keyword = searchKeyword.toLowerCase().trim();
    return subAppConfigs.filter(
      app =>
        app.title.toLowerCase().includes(keyword) ||
        app.name.toLowerCase().includes(keyword) ||
        app.description?.toLowerCase().includes(keyword)
    );
  }, [searchKeyword]);

  // 获取所有一级分类（按 order 排序）
  const categories = useMemo(() => {
    return Object.entries(categoryConfig)
      .sort(([, a], [, b]) => a.order - b.order)
      .map(([key, config]) => ({
        key,
        label: config.label,
        icon: config.icon,
        order: config.order,
      }));
  }, []);

  // 按一级分类和二级分类分组（按 order 排序）
  const groupedByCategory = useMemo(() => {
    const result: Record<string, Category> = {};

    // 按 order 排序后遍历一级分类
    const sortedCategories = Object.entries(categoryConfig).sort(
      ([, a], [, b]) => a.order - b.order
    );

    sortedCategories.forEach(([catKey, catConfig]) => {
      // 特殊处理"所有产品"分类
      if (catKey === 'all') {
        if (filteredApps.length > 0) {
          // 按一级分类分组，每个一级分类作为一个"二级分类"显示
          const categoryMap: Record<string, SubAppConfig[]> = {};
          filteredApps.forEach(app => {
            const appCat = app.category;
            if (!categoryMap[appCat]) {
              categoryMap[appCat] = [];
            }
            categoryMap[appCat]!.push(app);
          });

          // 按一级分类的 order 排序
          const subCategories: SubCategory[] = Object.entries(categoryMap)
            .filter(([key]) => key !== 'all')
            .sort(([keyA], [keyB]) => {
              const orderA = categoryConfig[keyA]?.order ?? 999;
              const orderB = categoryConfig[keyB]?.order ?? 999;
              return orderA - orderB;
            })
            .map(([key, apps]) => ({
              key,
              label: categoryConfig[key]?.label || key,
              apps,
            }));

          result[catKey] = {
            key: catKey,
            label: catConfig.label,
            icon: catConfig.icon,
            subCategories,
          };
        }
        return;
      }

      const categoryApps = filteredApps.filter(app => app.category === catKey);

      if (categoryApps.length > 0) {
        // 按二级分类分组
        const subCatMap: Record<string, SubAppConfig[]> = {};
        categoryApps.forEach(app => {
          const subCat = app.subCategory;
          if (!subCatMap[subCat]) {
            subCatMap[subCat] = [];
          }
          subCatMap[subCat]!.push(app);
        });

        // 按二级分类的 order 排序
        const subCategories: SubCategory[] = Object.entries(subCatMap)
          .sort(([keyA], [keyB]) => {
            const orderA = subCategoryConfig[keyA]?.order ?? 999;
            const orderB = subCategoryConfig[keyB]?.order ?? 999;
            return orderA - orderB;
          })
          .map(([subKey, apps]) => ({
            key: subKey,
            label: subCategoryConfig[subKey]?.label || subKey,
            apps,
          }));

        result[catKey] = {
          key: catKey,
          label: catConfig.label,
          icon: catConfig.icon,
          subCategories,
        };
      }
    });

    return result;
  }, [filteredApps]);

  return {
    allApps: subAppConfigs,
    filteredApps,
    categories,
    groupedByCategory,
  };
}

export interface FavoriteCategory {
  key: string;
  label: string;
  apps: SubAppConfig[];
}

/**
 * 获取收藏的应用配置
 */
export function useFavoriteApps() {
  const { favoriteApps, toggleFavorite, isFavorite } = useFavoritesStore();

  const favoriteAppConfigs = useMemo(() => {
    return favoriteApps
      .map(appName => subAppConfigs.find(app => app.name === appName))
      .filter((app): app is SubAppConfig => app !== undefined);
  }, [favoriteApps]);

  // 按一级分类分组收藏的应用
  const favoritesByCategory = useMemo(() => {
    const categoryMap: Record<string, SubAppConfig[]> = {};

    favoriteAppConfigs.forEach(app => {
      const catKey = app.category;
      if (!categoryMap[catKey]) {
        categoryMap[catKey] = [];
      }
      categoryMap[catKey]!.push(app);
    });

    // 按一级分类的 order 排序
    const result: FavoriteCategory[] = Object.entries(categoryMap)
      .sort(([keyA], [keyB]) => {
        const orderA = categoryConfig[keyA]?.order ?? 999;
        const orderB = categoryConfig[keyB]?.order ?? 999;
        return orderA - orderB;
      })
      .map(([key, apps]) => ({
        key,
        label: categoryConfig[key]?.label || key,
        apps,
      }));

    return result;
  }, [favoriteAppConfigs]);

  return {
    favoriteApps,
    favoriteAppConfigs,
    favoritesByCategory,
    toggleFavorite,
    isFavorite,
  };
}
