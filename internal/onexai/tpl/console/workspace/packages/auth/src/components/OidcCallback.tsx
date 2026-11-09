/**
 * OidcCallback - OIDC 回调页面组件
 */

import { type FC, useEffect, useState } from 'react';
import { useNavigate } from 'react-router';
import { Spin, Result, App } from 'antd';
import { useAuth } from '../hooks/useAuth';
import type { AuthError } from '../types';

/**
 * OidcCallback Props
 */
export interface OidcCallbackProps {
  /** 成功后跳转的路径 */
  successRedirect?: string;
  /** 失败后跳转的路径 */
  errorRedirect?: string;
  /** 加载中显示的文字 */
  loadingText?: string;
  /** 自定义成功回调 */
  onSuccess?: () => void;
  /** 自定义失败回调 */
  onError?: (error: AuthError) => void;
}

/**
 * OidcCallback 组件
 *
 * OIDC 登录回调页面，处理 OIDC 提供商的回调
 *
 * @example
 * ```tsx
 * // 在路由中使用
 * <Route path="/auth/callback" element={<OidcCallback />} />
 *
 * // 自定义行为
 * <Route
 *   path="/auth/callback"
 *   element={
 *     <OidcCallback
 *       successRedirect="/dashboard"
 *       errorRedirect="/login"
 *       loadingText="Completing sign in..."
 *     />
 *   }
 * />
 * ```
 */
export const OidcCallback: FC<OidcCallbackProps> = ({
  successRedirect = '/',
  errorRedirect = '/login',
  loadingText = 'Completing sign in...',
  onSuccess,
  onError,
}) => {
  const navigate = useNavigate();
  const { handleOidcCallback } = useAuth();
  const { message: messageApi } = App.useApp();
  const [error, setError] = useState<AuthError | null>(null);

  useEffect(() => {
    let mounted = true;

    const processCallback = async () => {
      try {
        const result = await handleOidcCallback();

        if (!mounted) return;

        if (result.success) {
          messageApi.success('Login successful');
          onSuccess?.();
          navigate(successRedirect, { replace: true });
        } else {
          const err = result.error || { code: 'CALLBACK_FAILED', message: 'Login failed' };
          setError(err);
          onError?.(err);
        }
      } catch (err) {
        if (!mounted) return;

        const error: AuthError = {
          code: 'CALLBACK_ERROR',
          message: err instanceof Error ? err.message : 'An error occurred',
        };
        setError(error);
        onError?.(error);
      }
    };

    processCallback();

    return () => {
      mounted = false;
    };
  }, [handleOidcCallback, navigate, successRedirect, messageApi, onSuccess, onError]);

  if (error) {
    return (
      <div
        style={{
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'center',
          minHeight: '100vh',
        }}
      >
        <Result
          status="error"
          title="Login Failed"
          subTitle={error.message}
          extra={
            <a href={errorRedirect} style={{ color: '#1890ff' }}>
              Return to login
            </a>
          }
        />
      </div>
    );
  }

  return (
    <div
      style={{
        display: 'flex',
        flexDirection: 'column',
        alignItems: 'center',
        justifyContent: 'center',
        minHeight: '100vh',
        gap: 16,
      }}
    >
      <Spin size="large" />
      <span style={{ color: '#666' }}>{loadingText}</span>
    </div>
  );
};

export default OidcCallback;
