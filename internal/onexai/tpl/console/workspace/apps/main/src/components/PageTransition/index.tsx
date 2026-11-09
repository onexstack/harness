import { type FC, type ReactNode, useEffect, useState, useRef } from 'react';
import { useLocation } from 'react-router';
import styles from './styles.module.scss';

export interface PageTransitionProps {
  children: ReactNode;
  /** 过渡动画类型 */
  type?: 'fade' | 'slide' | 'scale';
  /** 动画持续时间(ms) */
  duration?: number;
}

/**
 * 页面过渡动画组件
 * 为路由切换提供平滑的过渡效果
 */
export const PageTransition: FC<PageTransitionProps> = ({
  children,
  type = 'fade',
  duration = 300,
}) => {
  const location = useLocation();
  const [displayChildren, setDisplayChildren] = useState(children);
  const [transitionStage, setTransitionStage] = useState<'enter' | 'exit' | 'idle'>('idle');
  const prevPathRef = useRef(location.pathname);

  useEffect(() => {
    // 路径变化时触发过渡
    if (prevPathRef.current !== location.pathname) {
      setTransitionStage('exit');

      const exitTimer = setTimeout(() => {
        setDisplayChildren(children);
        setTransitionStage('enter');

        const enterTimer = setTimeout(() => {
          setTransitionStage('idle');
        }, duration);

        return () => clearTimeout(enterTimer);
      }, duration / 2);

      prevPathRef.current = location.pathname;
      return () => clearTimeout(exitTimer);
    } else {
      // 首次渲染或相同路径
      setDisplayChildren(children);
      setTransitionStage('enter');

      const timer = setTimeout(() => {
        setTransitionStage('idle');
      }, duration);

      return () => clearTimeout(timer);
    }
  }, [children, location.pathname, duration]);

  const transitionClass = `${styles.transition} ${styles[type]} ${styles[transitionStage]}`;

  return (
    <div
      className={transitionClass}
      style={{ '--transition-duration': `${duration}ms` } as React.CSSProperties}
    >
      {displayChildren}
    </div>
  );
};

export default PageTransition;
