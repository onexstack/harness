import { DashboardOutlined, AppstoreOutlined } from '@ant-design/icons';
import type { MenuProps } from 'antd';

export type MenuItem = Required<MenuProps>['items'][number];

/**
 * 子应用菜单配置
 *
 * 添加新页面后，请在此处添加对应的菜单项：
 * {
 *   key: '/your-path',      // 路由路径
 *   icon: <YourIcon />,     // 菜单图标
 *   label: '菜单名称',       // 菜单显示名称
 * }
 *
 * 支持嵌套菜单：
 * {
 *   key: 'parent',
 *   icon: <ParentIcon />,
 *   label: '父菜单',
 *   children: [
 *     { key: '/parent/child1', label: '子菜单1' },
 *     { key: '/parent/child2', label: '子菜单2' },
 *   ],
 * }
 */
export const menuItems: MenuItem[] = [
  {
    key: '/dashboard',
    icon: <DashboardOutlined />,
    label: 'Dashboard',
  },
  {
    key: '/demo',
    icon: <AppstoreOutlined />,
    label: 'Demo',
  },
];
