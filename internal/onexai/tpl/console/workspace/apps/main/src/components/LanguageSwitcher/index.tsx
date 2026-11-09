import { type FC } from 'react';
import { Dropdown, type MenuProps } from 'antd';
import { GlobalOutlined } from '@ant-design/icons';
import { useTranslation } from 'react-i18next';
import { useAppStore } from '@/store/app';
import styles from './styles.module.scss';

const languages = [
  { key: 'zh-CN', label: '简体中文', flag: '🇨🇳' },
  { key: 'en-US', label: 'English', flag: '🇺🇸' },
];

export const LanguageSwitcher: FC = () => {
  const { locale, setLocale } = useAppStore();
  const { i18n } = useTranslation();

  const currentLang = languages.find(lang => lang.key === locale) || languages[0];

  const menuItems: MenuProps['items'] = languages.map(lang => ({
    key: lang.key,
    label: (
      <div className={styles.menuItem}>
        <span className={styles.flag}>{lang.flag}</span>
        <span className={styles.langName}>{lang.label}</span>
        {locale === lang.key && <span className={styles.checkmark}>✓</span>}
      </div>
    ),
  }));

  const handleLanguageChange: MenuProps['onClick'] = ({ key }) => {
    setLocale(key);
    i18n.changeLanguage(key);
  };

  return (
    <Dropdown
      menu={{ items: menuItems, onClick: handleLanguageChange }}
      placement="bottomRight"
      trigger={['click']}
      overlayClassName={styles.dropdown}
    >
      <div className={styles.switcher}>
        <span className={styles.flag}>{currentLang.flag}</span>
        <GlobalOutlined className={styles.icon} />
      </div>
    </Dropdown>
  );
};

export default LanguageSwitcher;
