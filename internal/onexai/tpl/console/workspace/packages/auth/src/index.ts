/**
 * @nexus/auth - Authentication Library
 *
 * 通用认证库，支持 LDAP 和 OIDC 认证方式，可用于主应用和独立子应用
 *
 * @example
 * ```tsx
 * // 主应用配置
 * import { AuthProvider, WujieAuthBridge, AuthGuard, useAuth } from '@nexus/auth';
 *
 * const authConfig = {
 *   provider: 'ldap',
 *   ldap: {
 *     loginEndpoint: '/api/auth/login',
 *     userInfoEndpoint: '/api/auth/userinfo',
 *   },
 * };
 *
 * function App() {
 *   return (
 *     <AuthProvider config={authConfig}>
 *       <WujieAuthBridge>
 *         <AppRoutes />
 *       </WujieAuthBridge>
 *     </AuthProvider>
 *   );
 * }
 * ```
 *
 * @packageDocumentation
 */

// ============================================================================
// Types
// ============================================================================

export type {
  // User
  AuthUser,
  // State
  AuthState,
  AuthError,
  // Credentials
  LoginCredentials,
  PasswordCredentials,
  OidcCredentials,
  // Result
  AuthResult,
  // Config
  AuthConfig,
  LdapConfig,
  OidcConfig,
  StorageType,
  AuthProviderType,
  // Provider Interface
  AuthProviderInterface,
  // Token
  JwtPayload,
  TokenData,
  // Events
  AuthEventType,
  AuthEvent,
  AuthEventListener,
  // Wujie
  WujieAuthState,
  WujieAuthProps,
  // Component Props
  AuthProviderProps,
  AuthGuardProps,
  GuestGuardProps,
  LoginPageProps,
} from './types';

// ============================================================================
// Core
// ============================================================================

export {
  // Client
  AuthClient,
  createAuthClient,
  // Storage
  TokenStorage,
  createTokenStorage,
  // Token Utils
  parseJwtPayload,
  isTokenExpired,
  getTokenExpiration,
  getTokenRemainingTime,
  extractUserFromToken,
  formatAuthHeader,
  extractTokenFromHeader,
} from './core';

// ============================================================================
// Providers
// ============================================================================

export {
  LdapAuthProvider,
  createLdapProvider,
  OidcAuthProvider,
  createOidcProvider,
} from './providers';

// ============================================================================
// Hooks
// ============================================================================

export {
  // Auth
  useAuth,
  type UseAuthReturn,
  // User
  useUser,
  useUserSafe,
  useRequiredUser,
  // Permission
  usePermission,
  type UsePermissionReturn,
  // Token
  useToken,
  type UseTokenReturn,
} from './hooks';

// ============================================================================
// Components
// ============================================================================

export {
  // Context
  AuthContext,
  useAuthContext,
  useAuthContextSafe,
  type AuthContextValue,
  // Provider
  AuthProvider,
  // Guards
  AuthGuard,
  GuestGuard,
  PermissionGuard,
  type PermissionGuardProps,
  // Pages
  LoginPage,
  OidcCallback,
  type OidcCallbackProps,
} from './components';

// ============================================================================
// Wujie Integration
// ============================================================================

export {
  // Bridge
  WujieAuthBridge,
  getAuthPropsForSubApp,
  // Hook
  useWujieAuth,
  type UseWujieAuthReturn,
  // Guard
  SubAppAuthGuard,
  type SubAppAuthGuardProps,
} from './wujie';
