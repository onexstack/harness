import { Card, type CardProps } from 'antd';
import { clsx } from 'clsx';
import type { FC, ReactNode } from 'react';
import styles from './styles.module.scss';

export interface PageCardProps extends Omit<CardProps, 'title'> {
  /** 卡片标题 */
  title?: ReactNode;
  /** 卡片副标题 */
  subtitle?: ReactNode;
  /** 右侧操作区域 */
  extra?: ReactNode;
  /** 卡片内容 */
  children?: ReactNode;
  /** 自定义类名 */
  className?: string;
  /** 是否带边框 */
  bordered?: boolean;
  /** 是否显示阴影 */
  shadow?: boolean;
}

/**
 * 页面卡片组件
 * 用于页面内容区块的统一展示
 */
export const PageCard: FC<PageCardProps> = ({
  title,
  subtitle,
  extra,
  children,
  className,
  bordered = false,
  shadow = true,
  ...props
}) => {
  const cardTitle = title ? (
    <div className={styles.header}>
      <div className={styles.titleWrapper}>
        <span className={styles.title}>{title}</span>
        {subtitle && <span className={styles.subtitle}>{subtitle}</span>}
      </div>
    </div>
  ) : undefined;

  return (
    <Card
      className={clsx(styles.card, shadow && styles.shadow, className)}
      title={cardTitle}
      extra={extra}
      bordered={bordered}
      {...props}
    >
      {children}
    </Card>
  );
};

export default PageCard;
