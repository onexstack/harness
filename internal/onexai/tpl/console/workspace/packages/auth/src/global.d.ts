declare module '*.module.scss' {
  const classes: { readonly [key: string]: string };
  export default classes;
}

declare module '*.scss' {
  const content: string;
  export default content;
}

// ============================================
// Wujie 微前端类型声明
// ============================================

/** Wujie 传递给子应用的 Props */
interface WujieProps {
  /** 子应用的基础路径 */
  basePath: string;
  /** 子应用内部的路由路径 */
  subPath: string;
  /** 其他自定义属性 */
  [key: string]: unknown;
}

/** Wujie 事件总线 */
interface WujieBus {
  /** 监听事件 */
  $on: (event: string, callback: (...args: unknown[]) => void) => void;
  /** 取消监听事件 */
  $off: (event: string, callback?: (...args: unknown[]) => void) => void;
  /** 触发事件 */
  $emit: (event: string, ...args: unknown[]) => void;
}

/** Wujie 实例 */
interface WujieInstance {
  /** Wujie 传递的 Props */
  props: WujieProps;
  /** 事件总线 */
  bus: WujieBus;
}

declare global {
  interface Window {
    /** 是否在 Wujie 微前端环境中运行 */
    __POWERED_BY_WUJIE__?: boolean;
    /** Wujie 挂载函数 */
    __WUJIE_MOUNT: () => void;
    /** Wujie 卸载函数 */
    __WUJIE_UNMOUNT: () => void;
    /** Wujie 实例 */
    $wujie?: WujieInstance;
  }
}
