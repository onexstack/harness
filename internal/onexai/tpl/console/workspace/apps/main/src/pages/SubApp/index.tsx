import { useState, useCallback, useRef, useEffect } from 'react';
import { useParams, useLocation, useNavigate } from 'react-router';
import WujieReact from 'wujie-react';
import { useSubAppConfig } from '@/hooks/useSubAppConfig';
import { SubAppLoader } from '@/components/SubAppLoader';
import styles from './styles.module.scss';

/** 新标签页已打开的应用记录 */
const newTabOpenedCache = new Set<string>();

/** 合并类名的辅助函数 */
const cx = (...classes: (string | boolean | undefined | null)[]) =>
  classes.filter(Boolean).join(' ');

/** 子应用加载状态 */
type LoadingState = 'config' | 'loading' | 'mounting' | 'ready' | 'error';

/** 记录已加载过的子应用（模块级别，跨组件实例共享） */
const loadedAppsCache = new Set<string>();

export default function SubAppPage() {
  const { appName } = useParams<{ appName: string }>();
  const location = useLocation();
  const navigate = useNavigate();
  const { config, loading: configLoading } = useSubAppConfig(appName);

  // 判断是否已加载过
  const isPreloaded = appName ? loadedAppsCache.has(appName) : false;

  // 子应用加载状态
  const [loadingState, setLoadingState] = useState<LoadingState>(isPreloaded ? 'ready' : 'config');
  const [isVisible, setIsVisible] = useState(isPreloaded);

  // 记录上一个应用名，用于检测应用切换
  const prevAppNameRef = useRef<string | undefined>(appName);

  // 应用切换时重置状态
  useEffect(() => {
    if (prevAppNameRef.current !== appName && appName) {
      const alreadyLoaded = loadedAppsCache.has(appName);

      if (alreadyLoaded) {
        // 已加载过的应用，直接显示
        setLoadingState('ready');
        // 使用 RAF 确保 DOM 更新后再显示
        requestAnimationFrame(() => {
          setIsVisible(true);
        });
      } else {
        // 新应用，需要完整加载流程
        setLoadingState('config');
        setIsVisible(false);
      }

      prevAppNameRef.current = appName;
    }
  }, [appName]);

  // 配置加载完成后更新状态
  useEffect(() => {
    if (!configLoading && config) {
      // 如果应用已经加载过，不再更新状态
      if (!loadedAppsCache.has(config.name)) {
        setLoadingState('loading');
      }
    } else if (!configLoading && !config) {
      setLoadingState('error');
    }
  }, [configLoading, config]);

  // 新标签页模式：自动打开新标签页
  useEffect(() => {
    if (!configLoading && config?.embedMode === 'newTab' && config.name) {
      // 避免重复打开（同一会话内）
      if (!newTabOpenedCache.has(config.name)) {
        newTabOpenedCache.add(config.name);
        const subPath = location.pathname.replace(`/app/${appName}`, '') || '/';
        window.open(config.url + subPath, '_blank', 'noopener,noreferrer');
      }
    }
  }, [configLoading, config, appName, location.pathname]);

  // 新标签页模式：点击再次打开
  const handleOpenNewTab = useCallback(() => {
    if (config) {
      const subPath = location.pathname.replace(`/app/${appName}`, '') || '/';
      window.open(config.url + subPath, '_blank', 'noopener,noreferrer');
    }
  }, [config, appName, location.pathname]);

  // 返回首页
  const handleGoHome = useCallback(() => {
    navigate('/home');
  }, [navigate]);

  // Wujie 生命周期回调
  const handleBeforeLoad = useCallback(() => {
    console.info(`[Wujie] ${config?.name} beforeLoad`);
    if (config?.name && !loadedAppsCache.has(config.name)) {
      setLoadingState('loading');
    }
  }, [config?.name]);

  const handleBeforeMount = useCallback(() => {
    console.info(`[Wujie] ${config?.name} beforeMount`);
    if (config?.name && !loadedAppsCache.has(config.name)) {
      setLoadingState('mounting');
    }
  }, [config?.name]);

  const handleAfterMount = useCallback(() => {
    console.info(`[Wujie] ${config?.name} afterMount`);
    if (config?.name) {
      loadedAppsCache.add(config.name);
    }
    setLoadingState('ready');
    // 延迟显示，确保过渡动画流畅
    requestAnimationFrame(() => {
      setIsVisible(true);
    });
  }, [config?.name]);

  const handleBeforeUnmount = useCallback(() => {
    console.info(`[Wujie] ${config?.name} beforeUnmount`);
    setIsVisible(false);
  }, [config?.name]);

  const handleAfterUnmount = useCallback(() => {
    console.info(`[Wujie] ${config?.name} afterUnmount`);
  }, [config?.name]);

  // 配置加载中或子应用加载中（已加载过的应用不显示 loader）
  const showLoader =
    !isPreloaded &&
    (loadingState === 'config' || loadingState === 'loading' || loadingState === 'mounting');

  // 错误状态
  if (loadingState === 'error' || (!configLoading && !config)) {
    return (
      <div className={styles.error}>
        <div className={styles.errorContent}>
          <div className={styles.errorIcon}>
            <span>⚠️</span>
          </div>
          <h2>应用不存在</h2>
          <p>未找到名为 &quot;{appName}&quot; 的子应用</p>
        </div>
      </div>
    );
  }

  // 新标签页模式：显示提示页面
  if (config?.embedMode === 'newTab') {
    return (
      <div className={styles.newTabWrapper}>
        <div className={styles.newTabContent}>
          <div className={styles.newTabIcon}>
            <span>{config.icon || '🔗'}</span>
          </div>
          <h2>{config.title}</h2>
          <p className={styles.newTabDescription}>
            {config.description || '该应用已在新标签页中打开'}
          </p>
          <p className={styles.newTabHint}>应用已在新标签页中打开，如未自动打开请点击下方按钮</p>
          <div className={styles.newTabActions}>
            <button className={styles.primaryBtn} onClick={handleOpenNewTab}>
              <span>🔗</span>
              再次打开
            </button>
            <button className={styles.secondaryBtn} onClick={handleGoHome}>
              <span>🏠</span>
              返回首页
            </button>
          </div>
        </div>
      </div>
    );
  }

  // 计算子应用内部路由
  const subPath = location.pathname.replace(`/app/${appName}`, '') || '/';

  return (
    <div className={styles.subAppWrapper}>
      {/* 加载动画层 */}
      <div className={cx(styles.loaderLayer, !showLoader && styles.hidden)}>
        <SubAppLoader
          appName={config?.name}
          appTitle={config?.title}
          appIcon={config?.icon}
          tip={
            loadingState === 'config'
              ? '正在获取应用配置...'
              : loadingState === 'mounting'
                ? '正在初始化应用...'
                : '正在加载应用资源...'
          }
        />
      </div>

      {/* 子应用容器 */}
      {config && (
        <div className={cx(styles.subAppContainer, isVisible && styles.visible)}>
          {config.embedMode === 'iframe' ? (
            /* 纯 iframe 嵌入模式 */
            <iframe
              src={config.url + subPath}
              title={config.title}
              className={styles.iframe}
              allow="clipboard-read; clipboard-write"
              onLoad={() => {
                console.info(`[Iframe] ${config.name} loaded`);
                if (config.name) {
                  loadedAppsCache.add(config.name);
                }
                setLoadingState('ready');
                requestAnimationFrame(() => {
                  setIsVisible(true);
                });
              }}
            />
          ) : (
            /* Wujie 微前端模式（默认） */
            <WujieReact
              name={config.name}
              url={config.url}
              sync={true}
              props={{
                basePath: `/app/${appName}`,
                subPath,
                // 传递应用配置给子应用
                appConfig: {
                  name: config.name,
                  title: config.title,
                  icon: config.icon,
                  description: config.description,
                  category: config.category,
                  subCategory: config.subCategory,
                },
              }}
              beforeLoad={handleBeforeLoad}
              beforeMount={handleBeforeMount}
              afterMount={handleAfterMount}
              beforeUnmount={handleBeforeUnmount}
              afterUnmount={handleAfterUnmount}
            />
          )}
        </div>
      )}
    </div>
  );
}
