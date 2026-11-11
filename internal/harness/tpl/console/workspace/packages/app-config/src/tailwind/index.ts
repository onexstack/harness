/**
 * Tailwind 配置类型（简化版，兼容 v4）
 */
export interface TailwindConfig {
  content: string[];
  theme?: {
    extend?: Record<string, unknown>;
    [key: string]: unknown;
  };
  plugins?: unknown[];
  corePlugins?: {
    preflight?: boolean;
    [key: string]: unknown;
  };
  [key: string]: unknown;
}

/**
 * Tailwind 配置选项
 */
export interface TailwindConfigOptions {
  /** 额外的 content 路径 */
  content?: string[];
  /** 是否包含 @nexus/ui 的路径（默认 true） */
  includeUiPackage?: boolean;
  /** 自定义主题配置 */
  theme?: TailwindConfig['theme'];
  /** 自定义插件 */
  plugins?: TailwindConfig['plugins'];
  /** 完整的扩展配置 */
  extends?: Partial<TailwindConfig>;
}

/**
 * 默认主题色配置（与 Ant Design 保持一致）
 */
const defaultColors = {
  primary: {
    DEFAULT: '#1677ff',
    50: '#e6f4ff',
    100: '#bae0ff',
    200: '#91caff',
    300: '#69b1ff',
    400: '#4096ff',
    500: '#1677ff',
    600: '#0958d9',
    700: '#003eb3',
    800: '#002c8c',
    900: '#001d66',
  },
};

/**
 * 创建 Tailwind 配置
 *
 * @example
 * // 基础使用
 * export default createTailwindConfig();
 *
 * @example
 * // 自定义配置
 * export default createTailwindConfig({
 *   content: ['./custom/**\/*.tsx'],
 *   theme: {
 *     extend: {
 *       colors: {
 *         secondary: '#ff4d4f',
 *       },
 *     },
 *   },
 * });
 */
export function createTailwindConfig(options: TailwindConfigOptions = {}): TailwindConfig {
  const {
    content = [],
    includeUiPackage = true,
    theme,
    plugins = [],
    extends: extendConfig,
  } = options;

  // 基础 content 配置
  const baseContent: string[] = ['./src/**/*.{js,ts,jsx,tsx}'];

  // 是否包含 UI 包的路径
  if (includeUiPackage) {
    baseContent.push('../../packages/ui/src/**/*.{js,ts,jsx,tsx}');
  }

  // 合并用户自定义的 content
  const finalContent = [...baseContent, ...content];

  // 基础配置
  const baseConfig: TailwindConfig = {
    content: finalContent,
    theme: {
      extend: {
        colors: defaultColors,
        ...theme?.extend,
      },
    },
    plugins: [...plugins],
    // 避免与 Ant Design 样式冲突
    corePlugins: {
      preflight: false,
    },
  };

  // 如果有扩展配置，进行合并
  if (extendConfig) {
    const extendContent = Array.isArray(extendConfig.content) ? extendConfig.content : [];
    return {
      ...baseConfig,
      ...extendConfig,
      content: [...finalContent, ...extendContent],
      theme: {
        ...baseConfig.theme,
        ...extendConfig.theme,
        extend: {
          ...baseConfig.theme?.extend,
          ...extendConfig.theme?.extend,
        },
      },
      plugins: [...(baseConfig.plugins || []), ...(extendConfig.plugins || [])],
    };
  }

  return baseConfig;
}

// 导出默认颜色配置，方便外部使用
export { defaultColors };
