/**
 * 通用组件类型
 */

/**
 * 分页参数
 */
export interface PaginationParams {
  page: number;
  pageSize: number;
}

/**
 * 分页响应
 */
export interface PaginationResponse<T> {
  data: T[];
  total: number;
  page: number;
  pageSize: number;
}

/**
 * 选项类型
 */
export interface Option<V = string | number> {
  label: string;
  value: V;
  disabled?: boolean;
  children?: Option<V>[];
}

/**
 * 树节点类型
 */
export interface TreeNode<T = unknown> {
  key: string | number;
  title: string;
  children?: TreeNode<T>[];
  data?: T;
  disabled?: boolean;
  isLeaf?: boolean;
}

/**
 * 表单字段类型
 */
export interface FormField {
  name: string;
  label: string;
  required?: boolean;
  rules?: unknown[];
  tooltip?: string;
}
