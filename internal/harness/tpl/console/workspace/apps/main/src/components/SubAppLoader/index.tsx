import { type FC } from 'react';
import styles from './styles.module.scss';

export interface SubAppLoaderProps {
  /** 应用名称 */
  appName?: string;
  /** 应用标题 */
  appTitle?: string;
  /** 应用图标 */
  appIcon?: string;
  /** 提示文本 */
  tip?: string;
}

/**
 * 子应用加载动画组件
 * 提供精美的加载过渡效果
 */
export const SubAppLoader: FC<SubAppLoaderProps> = ({
  appName,
  appTitle,
  appIcon,
  tip = '正在加载应用...',
}) => {
  return (
    <div className={styles.loaderContainer}>
      {/* 背景装饰 */}
      <div className={styles.backgroundDecor}>
        <div className={styles.orb1} />
        <div className={styles.orb2} />
        <div className={styles.orb3} />
      </div>

      {/* 加载内容 */}
      <div className={styles.loaderContent}>
        {/* 图标容器 */}
        <div className={styles.iconWrapper}>
          <div className={styles.iconRing}>
            <div className={styles.ringSegment} />
            <div className={styles.ringSegment} />
            <div className={styles.ringSegment} />
          </div>
          <div className={styles.iconInner}>
            {appIcon ? (
              <span className={styles.appIcon}>{appIcon}</span>
            ) : (
              <div className={styles.defaultIcon}>
                <span className={styles.iconGlyph}>{appName?.charAt(0).toUpperCase() || 'N'}</span>
              </div>
            )}
          </div>
        </div>

        {/* 应用名称 */}
        {appTitle && <h3 className={styles.appTitle}>{appTitle}</h3>}

        {/* 加载指示器 */}
        <div className={styles.loadingIndicator}>
          <div className={styles.progressBar}>
            <div className={styles.progressFill} />
          </div>
          <span className={styles.loadingText}>{tip}</span>
        </div>

        {/* 脉冲点 */}
        <div className={styles.pulseContainer}>
          <span className={styles.pulseDot} style={{ animationDelay: '0ms' }} />
          <span className={styles.pulseDot} style={{ animationDelay: '150ms' }} />
          <span className={styles.pulseDot} style={{ animationDelay: '300ms' }} />
        </div>
      </div>
    </div>
  );
};

export default SubAppLoader;
