import { useEffect, useRef } from 'react';

/**
 * 组件卸载时执行
 * @param fn - 卸载时执行的函数
 */
export function useUnmount(fn: () => void): void {
  const fnRef = useRef(fn);
  fnRef.current = fn;

  useEffect(
    () => () => {
      fnRef.current();
    },
    []
  );
}
