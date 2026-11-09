import { type FC } from 'react';
import { Tooltip } from 'antd';
import { useAppStore } from '@/store/app';
import styles from './styles.module.scss';

export const ThemeSwitcher: FC = () => {
  const { theme, setTheme } = useAppStore();

  const toggleTheme = () => {
    setTheme(theme === 'light' ? 'dark' : 'light');
  };

  return (
    <Tooltip title={theme === 'light' ? '切换暗色主题' : '切换亮色主题'} placement="bottom">
      <div className={styles.switcher} onClick={toggleTheme}>
        <div className={`${styles.iconWrapper} ${theme === 'dark' ? styles.dark : ''}`}>
          {theme === 'light' ? (
            <span className={styles.icon}>☀️</span>
          ) : (
            <span className={styles.icon}>🌙</span>
          )}
        </div>
      </div>
    </Tooltip>
  );
};

export default ThemeSwitcher;
