import { type FC } from 'react';
import { Dropdown, Tag, type MenuProps } from 'antd';
import { SwapOutlined } from '@ant-design/icons';
import { useTranslation } from 'react-i18next';
import { useAppStore, type Environment } from '@/store/app';
import styles from './styles.module.scss';

interface EnvironmentConfig {
  key: Environment;
  label: string;
  labelEn: string;
  color: string;
  tagColor: string;
}

const environments: EnvironmentConfig[] = [
  {
    key: 'test',
    label: '测试环境',
    labelEn: 'Test',
    color: '#faad14',
    tagColor: 'warning',
  },
  {
    key: 'prod',
    label: '生产环境',
    labelEn: 'Prod',
    color: '#52c41a',
    tagColor: 'success',
  },
];

export const EnvironmentSwitcher: FC = () => {
  const { environment, setEnvironment } = useAppStore();
  const { i18n } = useTranslation();

  const currentEnv = environments.find(env => env.key === environment) || environments[0];
  const isEnglish = i18n.language === 'en-US';

  const menuItems: MenuProps['items'] = environments.map(env => ({
    key: env.key,
    label: (
      <div className={styles.menuItem}>
        <span className={styles.envDot} style={{ backgroundColor: env.color }} />
        <span className={styles.envName}>{isEnglish ? env.labelEn : env.label}</span>
        {environment === env.key && <span className={styles.checkmark}>✓</span>}
      </div>
    ),
  }));

  const handleEnvironmentChange: MenuProps['onClick'] = ({ key }) => {
    setEnvironment(key as Environment);
    // 这里可以添加环境切换后的回调逻辑，比如刷新页面或重新获取数据
    window.dispatchEvent(new CustomEvent('environment-change', { detail: { environment: key } }));
  };

  return (
    <Dropdown
      menu={{ items: menuItems, onClick: handleEnvironmentChange }}
      placement="bottomRight"
      trigger={['click']}
      overlayClassName={styles.dropdown}
    >
      <div className={styles.switcher}>
        <Tag color={currentEnv.tagColor} className={styles.envTag}>
          {isEnglish ? currentEnv.labelEn : currentEnv.label}
        </Tag>
        <SwapOutlined className={styles.icon} />
      </div>
    </Dropdown>
  );
};

export default EnvironmentSwitcher;
