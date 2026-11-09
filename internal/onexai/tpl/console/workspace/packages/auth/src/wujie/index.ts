/**
 * Wujie Integration - 微前端认证集成
 */

export { WujieAuthBridge, getAuthPropsForSubApp } from './WujieAuthBridge';
export { useWujieAuth, type UseWujieAuthReturn } from './useWujieAuth';
export { SubAppAuthGuard, type SubAppAuthGuardProps } from './SubAppAuthGuard';

// Wujie utilities
export {
  isInWujie,
  getWujieProps,
  getWujieBus,
  onWujieEvent,
  emitWujieEvent,
  type WujieBus,
  type WujieProps,
  type WujieInstance,
} from './utils';
