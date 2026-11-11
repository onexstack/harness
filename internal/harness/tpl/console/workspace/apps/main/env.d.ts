/// <reference types="@nexus/app-config/types" />

// ============================================
// wujie-react 类型声明
// ============================================
declare module 'wujie-react' {
  import { Component, ReactNode } from 'react';

  export interface WujieReactProps {
    /** 子应用名称 */
    name: string;
    /** 子应用入口 URL */
    url: string;
    /** 是否同步路由 */
    sync?: boolean;
    /** 子应用根节点选择器 */
    el?: string | HTMLElement;
    /** 是否使用 alive 模式 */
    alive?: boolean;
    /** 传递给子应用的 props */
    props?: Record<string, unknown>;
    /** 自定义 fetch */
    fetch?: typeof fetch;
    /** JS 执行前钩子 */
    beforeLoad?: () => void;
    /** 子应用挂载前钩子 */
    beforeMount?: () => void;
    /** 子应用挂载后钩子 */
    afterMount?: () => void;
    /** 子应用卸载前钩子 */
    beforeUnmount?: () => void;
    /** 子应用卸载后钩子 */
    afterUnmount?: () => void;
    /** 加载失败时的回调 */
    loadError?: (url: string, e: Error) => ReactNode;
    /** 子应用激活前钩子 */
    activated?: () => void;
    /** 子应用失活后钩子 */
    deactivated?: () => void;
  }

  export default class WujieReact extends Component<WujieReactProps> {}
}
