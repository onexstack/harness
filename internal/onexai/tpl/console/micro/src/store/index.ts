/**
 * 业务状态管理
 *
 * 在这里定义和导出应用的业务状态 Store。
 *
 * 注意：
 * - 应用级状态（主题、语言、侧边栏）由 @nexus/sub-app-runtime 统一管理
 * - 使用 useAppStore、useTheme、useLocale 等 hooks 访问
 * - 此文件仅用于业务相关的状态管理
 *
 * @example
 * ```ts
 * // 创建业务 Store
 * import { create } from 'zustand';
 *
 * interface OrderState {
 *   orders: Order[];
 *   loading: boolean;
 *   fetchOrders: () => Promise<void>;
 * }
 *
 * export const useOrderStore = create<OrderState>((set) => ({
 *   orders: [],
 *   loading: false,
 *   fetchOrders: async () => {
 *     set({ loading: true });
 *     const orders = await OrderService.getList();
 *     set({ orders, loading: false });
 *   },
 * }));
 * ```
 */

// 在此导出业务 Store
// export * from './order';
// export * from './product';
