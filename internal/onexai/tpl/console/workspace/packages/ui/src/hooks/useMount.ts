import { useEffect } from 'react';

/**
 * 组件挂载时执行
 * @param fn - 挂载时执行的函数
 */
export function useMount(fn: () => void): void {
  useEffect(() => {
    fn();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);
}
