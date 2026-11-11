import {
  chunk,
  compact,
  difference,
  flatten,
  groupBy,
  intersection,
  orderBy,
  sortBy,
  union,
  uniq,
  uniqBy,
} from 'lodash-es';

export {
  chunk,
  compact,
  difference,
  flatten,
  groupBy,
  intersection,
  orderBy,
  sortBy,
  union,
  uniq,
  uniqBy,
};

/**
 * 将树形结构转换为扁平数组
 * @param tree - 树形结构
 * @param childrenKey - 子节点键名
 * @returns 扁平数组
 */
export function flattenTree<T extends Record<string, unknown>>(
  tree: T[],
  childrenKey = 'children'
): T[] {
  const result: T[] = [];

  function traverse(nodes: T[]) {
    for (const node of nodes) {
      const children = node[childrenKey] as T[] | undefined;
      const nodeWithoutChildren = { ...node };
      delete nodeWithoutChildren[childrenKey];
      result.push(nodeWithoutChildren as T);

      if (children && Array.isArray(children)) {
        traverse(children);
      }
    }
  }

  traverse(tree);
  return result;
}

/**
 * 将扁平数组转换为树形结构
 * @param items - 扁平数组
 * @param idKey - ID 键名
 * @param parentKey - 父 ID 键名
 * @param childrenKey - 子节点键名
 * @returns 树形结构
 */
export function arrayToTree<T extends Record<string, unknown>>(
  items: T[],
  idKey = 'id',
  parentKey = 'parentId',
  childrenKey = 'children'
): T[] {
  const result: T[] = [];
  const itemMap = new Map<unknown, T & { [key: string]: T[] }>();

  // 创建映射
  for (const item of items) {
    itemMap.set(item[idKey], { ...item, [childrenKey]: [] } as T & { [key: string]: T[] });
  }

  // 构建树
  for (const item of items) {
    const current = itemMap.get(item[idKey]) as T & { [key: string]: T[] };
    const parentId = item[parentKey];

    if (parentId === null || parentId === undefined) {
      result.push(current);
    } else {
      const parent = itemMap.get(parentId);
      if (parent) {
        (parent[childrenKey] as T[]).push(current);
      }
    }
  }

  return result;
}

/**
 * 查找树中的节点
 * @param tree - 树形结构
 * @param predicate - 匹配函数
 * @param childrenKey - 子节点键名
 * @returns 匹配的节点
 */
export function findInTree<T extends Record<string, unknown>>(
  tree: T[],
  predicate: (node: T) => boolean,
  childrenKey = 'children'
): T | undefined {
  for (const node of tree) {
    if (predicate(node)) {
      return node;
    }

    const children = node[childrenKey] as T[] | undefined;
    if (children && Array.isArray(children)) {
      const found = findInTree(children, predicate, childrenKey);
      if (found) {
        return found;
      }
    }
  }

  return undefined;
}

/**
 * 过滤树中的节点
 * @param tree - 树形结构
 * @param predicate - 匹配函数
 * @param childrenKey - 子节点键名
 * @returns 过滤后的树
 */
export function filterTree<T extends Record<string, unknown>>(
  tree: T[],
  predicate: (node: T) => boolean,
  childrenKey = 'children'
): T[] {
  return tree
    .filter(node => {
      const children = node[childrenKey] as T[] | undefined;
      if (children && Array.isArray(children)) {
        const filteredChildren = filterTree(children, predicate, childrenKey);
        if (filteredChildren.length > 0) {
          return true;
        }
      }
      return predicate(node);
    })
    .map(node => {
      const children = node[childrenKey] as T[] | undefined;
      if (children && Array.isArray(children)) {
        return {
          ...node,
          [childrenKey]: filterTree(children, predicate, childrenKey),
        };
      }
      return node;
    });
}
