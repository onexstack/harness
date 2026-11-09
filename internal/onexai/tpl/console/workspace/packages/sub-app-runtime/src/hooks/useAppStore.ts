import { useAppStoreState } from '../context';
import type { AppStore, AppState } from '../types';

/**
 * 使用应用状态
 *
 * @returns 完整的应用状态和操作方法
 *
 * @example
 * ```tsx
 * function Sidebar() {
 *   const { collapsed, toggleCollapsed, theme } = useAppStore();
 *   return (
 *     <div className={collapsed ? 'w-16' : 'w-64'}>
 *       <button onClick={toggleCollapsed}>Toggle</button>
 *     </div>
 *   );
 * }
 * ```
 */
export function useAppStore(): AppStore {
  return useAppStoreState();
}

/**
 * 选择性订阅应用状态
 * 使用 selector 可以避免不必要的重渲染
 *
 * @param selector - 状态选择器函数
 * @returns 选择的状态值
 *
 * @example
 * ```tsx
 * function ThemeIndicator() {
 *   // 只在 theme 变化时重渲染
 *   const theme = useAppStoreSelector(state => state.theme);
 *   return <span>{theme}</span>;
 * }
 * ```
 */
export function useAppStoreSelector<T>(selector: (state: AppStore) => T): T {
  return useAppStoreState(selector);
}

/**
 * 获取侧边栏折叠状态
 *
 * @returns [collapsed, toggleCollapsed]
 *
 * @example
 * ```tsx
 * function SiderToggle() {
 *   const [collapsed, toggleCollapsed] = useCollapsed();
 *   return <button onClick={toggleCollapsed}>{collapsed ? 'Expand' : 'Collapse'}</button>;
 * }
 * ```
 */
export function useCollapsed(): [boolean, () => void] {
  const collapsed = useAppStoreState(state => state.collapsed);
  const toggleCollapsed = useAppStoreState(state => state.toggleCollapsed);
  return [collapsed, toggleCollapsed];
}

/**
 * 获取当前主题
 *
 * @returns [theme, setTheme]
 *
 * @example
 * ```tsx
 * function ThemeSwitcher() {
 *   const [theme, setTheme] = useTheme();
 *   return (
 *     <button onClick={() => setTheme(theme === 'light' ? 'dark' : 'light')}>
 *       {theme}
 *     </button>
 *   );
 * }
 * ```
 */
export function useTheme(): [AppState['theme'], (theme: AppState['theme']) => void] {
  const theme = useAppStoreState(state => state.theme);
  const setTheme = useAppStoreState(state => state.setTheme);
  return [theme, setTheme];
}

/**
 * 获取当前语言
 *
 * @returns [locale, setLocale]
 *
 * @example
 * ```tsx
 * function LanguageSwitcher() {
 *   const [locale, setLocale] = useLocale();
 *   return (
 *     <select value={locale} onChange={(e) => setLocale(e.target.value)}>
 *       <option value="zh-CN">中文</option>
 *       <option value="en-US">English</option>
 *     </select>
 *   );
 * }
 * ```
 */
export function useLocale(): [AppState['locale'], (locale: AppState['locale']) => void] {
  const locale = useAppStoreState(state => state.locale);
  const setLocale = useAppStoreState(state => state.setLocale);
  return [locale, setLocale];
}
