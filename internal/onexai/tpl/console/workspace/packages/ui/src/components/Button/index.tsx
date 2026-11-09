import { Button as AntButton, type ButtonProps as AntButtonProps } from 'antd';
import { clsx } from 'clsx';
import type { FC, ReactNode } from 'react';
import styles from './styles.module.scss';

export interface ButtonProps extends Omit<AntButtonProps, 'children'> {
  /** 按钮内容 */
  children?: ReactNode;
  /** 自定义类名 */
  className?: string;
  /** 是否显示加载中省略号动画 */
  loadingDots?: boolean;
}

/**
 * 业务按钮组件
 * 基于 Ant Design Button 封装，提供统一的样式和行为
 */
export const Button: FC<ButtonProps> = ({
  children,
  className,
  loading,
  loadingDots,
  ...props
}) => {
  return (
    <AntButton className={clsx(styles.button, className)} loading={loading} {...props}>
      {children}
      {loadingDots && loading && <span className={styles.dots}>...</span>}
    </AntButton>
  );
};

export default Button;
