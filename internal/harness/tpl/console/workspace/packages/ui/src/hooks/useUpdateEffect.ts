import { useEffect, useRef, type DependencyList, type EffectCallback } from 'react';

/**
 * 仅在更新时执行的 effect（跳过首次渲染）
 * @param effect - effect 函数
 * @param deps - 依赖数组
 */
export function useUpdateEffect(effect: EffectCallback, deps?: DependencyList): void {
  const isMounted = useRef(false);

  useEffect(() => {
    if (!isMounted.current) {
      isMounted.current = true;
      return;
    }

    return effect();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, deps);
}
