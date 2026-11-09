/**
 * __TITLE_CASE_NAME__ 应用入口
 *
 * 使用 @nexus/sub-app-runtime 创建子应用。
 * 核心逻辑由运行时统一管理，用户只需关注 app.config.tsx 中的业务配置。
 */
import { createSubApp } from '@nexus/sub-app-runtime';
import config from './app.config';
import './styles/index.scss';

createSubApp(config);
