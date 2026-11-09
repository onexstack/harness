import { useState } from 'react';
import { Input, Card, Row, Col, Tag, Typography, Empty } from 'antd';
import {
  SearchOutlined,
  BookOutlined,
  ApiOutlined,
  ToolOutlined,
  RocketOutlined,
  QuestionCircleOutlined,
  FileTextOutlined,
} from '@ant-design/icons';
import { useTranslation } from 'react-i18next';
import { PageCard } from '@nexus/ui';
import styles from './styles.module.scss';

const { Title, Paragraph } = Typography;

interface DocCategory {
  key: string;
  icon: React.ReactNode;
  titleKey: string;
  descKey: string;
  color: string;
  docs: DocItem[];
}

interface DocItem {
  key: string;
  titleKey: string;
  descKey: string;
  tags: string[];
  url?: string;
}

// 文档分类数据
const docCategories: DocCategory[] = [
  {
    key: 'getting-started',
    icon: <RocketOutlined />,
    titleKey: '快速开始',
    descKey: '快速上手 OneX 平台',
    color: '#1677ff',
    docs: [
      {
        key: 'intro',
        titleKey: '平台介绍',
        descKey: '了解 OneX 平台的核心功能和架构',
        tags: ['入门'],
      },
      {
        key: 'quick-start',
        titleKey: '快速入门指南',
        descKey: '10 分钟快速开始使用平台',
        tags: ['入门', '教程'],
      },
      {
        key: 'environment',
        titleKey: '环境配置',
        descKey: '开发环境搭建和配置说明',
        tags: ['配置'],
      },
    ],
  },
  {
    key: 'development',
    icon: <ToolOutlined />,
    titleKey: '开发指南',
    descKey: '详细的开发文档和最佳实践',
    color: '#52c41a',
    docs: [
      {
        key: 'project-structure',
        titleKey: '项目结构',
        descKey: 'Monorepo 项目结构和目录说明',
        tags: ['架构'],
      },
      {
        key: 'create-app',
        titleKey: '创建子应用',
        descKey: '如何创建和开发微前端子应用',
        tags: ['微前端', '教程'],
      },
      {
        key: 'components',
        titleKey: '组件开发',
        descKey: '业务组件库使用和开发规范',
        tags: ['组件'],
      },
      {
        key: 'state-management',
        titleKey: '状态管理',
        descKey: 'Zustand 状态管理最佳实践',
        tags: ['状态管理'],
      },
    ],
  },
  {
    key: 'api',
    icon: <ApiOutlined />,
    titleKey: 'API 文档',
    descKey: '接口文档和 SDK 使用说明',
    color: '#faad14',
    docs: [
      {
        key: 'api-client',
        titleKey: 'API 客户端',
        descKey: 'API 客户端配置和使用方法',
        tags: ['API'],
      },
      {
        key: 'openapi-generate',
        titleKey: 'OpenAPI 生成',
        descKey: '从 OpenAPI 规范自动生成 SDK',
        tags: ['API', '工具'],
      },
    ],
  },
  {
    key: 'best-practices',
    icon: <BookOutlined />,
    titleKey: '最佳实践',
    descKey: '编码规范和最佳实践',
    color: '#722ed1',
    docs: [
      {
        key: 'code-style',
        titleKey: '代码规范',
        descKey: 'ESLint、Prettier 代码风格指南',
        tags: ['规范'],
      },
      {
        key: 'git-workflow',
        titleKey: 'Git 工作流',
        descKey: '分支管理和提交规范',
        tags: ['Git', '规范'],
      },
      {
        key: 'testing',
        titleKey: '测试指南',
        descKey: '单元测试和集成测试实践',
        tags: ['测试'],
      },
    ],
  },
  {
    key: 'faq',
    icon: <QuestionCircleOutlined />,
    titleKey: '常见问题',
    descKey: '常见问题解答和故障排除',
    color: '#eb2f96',
    docs: [
      {
        key: 'troubleshooting',
        titleKey: '故障排除',
        descKey: '常见问题诊断和解决方案',
        tags: ['FAQ'],
      },
      {
        key: 'faq',
        titleKey: 'FAQ',
        descKey: '开发过程中的常见问题解答',
        tags: ['FAQ'],
      },
    ],
  },
];

export default function DocsPage() {
  const { t } = useTranslation();
  const [searchValue, setSearchValue] = useState('');
  const [selectedCategory, setSelectedCategory] = useState<string | null>(null);

  // 过滤文档
  const filteredCategories = docCategories
    .map(category => ({
      ...category,
      docs: category.docs.filter(doc => {
        const matchSearch =
          !searchValue ||
          t(doc.titleKey).toLowerCase().includes(searchValue.toLowerCase()) ||
          t(doc.descKey).toLowerCase().includes(searchValue.toLowerCase()) ||
          doc.tags.some(tag => tag.toLowerCase().includes(searchValue.toLowerCase()));
        const matchCategory = !selectedCategory || category.key === selectedCategory;
        return matchSearch && matchCategory;
      }),
    }))
    .filter(category => category.docs.length > 0);

  const handleDocClick = (doc: DocItem) => {
    // 这里可以跳转到具体的文档页面
    console.log('Navigate to doc:', doc.key);
  };

  return (
    <div className={styles.docsPage}>
      {/* 搜索区域 */}
      <div className={styles.searchSection}>
        <div className={styles.searchHeader}>
          <FileTextOutlined className={styles.headerIcon} />
          <Title level={2} className={styles.headerTitle}>
            {t('文档中心')}
          </Title>
        </div>
        <Paragraph className={styles.headerDesc}>
          {t('查找技术文档、开发指南和 API 参考')}
        </Paragraph>
        <Input
          size="large"
          placeholder={t('搜索文档...')}
          prefix={<SearchOutlined />}
          className={styles.searchInput}
          value={searchValue}
          onChange={e => setSearchValue(e.target.value)}
          allowClear
        />
      </div>

      {/* 分类标签 */}
      <div className={styles.categoryTags}>
        <Tag
          className={`${styles.categoryTag} ${!selectedCategory ? styles.active : ''}`}
          onClick={() => setSelectedCategory(null)}
        >
          {t('全部')}
        </Tag>
        {docCategories.map(category => (
          <Tag
            key={category.key}
            className={`${styles.categoryTag} ${selectedCategory === category.key ? styles.active : ''}`}
            onClick={() => setSelectedCategory(category.key)}
          >
            {category.icon}
            <span>{t(category.titleKey)}</span>
          </Tag>
        ))}
      </div>

      {/* 文档列表 */}
      {filteredCategories.length > 0 ? (
        filteredCategories.map(category => (
          <PageCard
            key={category.key}
            title={
              <div className={styles.categoryTitle}>
                <span className={styles.categoryIcon} style={{ color: category.color }}>
                  {category.icon}
                </span>
                {t(category.titleKey)}
              </div>
            }
            subtitle={t(category.descKey)}
            className={styles.categoryCard}
          >
            <Row gutter={[16, 16]}>
              {category.docs.map(doc => (
                <Col xs={24} sm={12} lg={8} key={doc.key}>
                  <Card hoverable className={styles.docCard} onClick={() => handleDocClick(doc)}>
                    <div className={styles.docContent}>
                      <h4 className={styles.docTitle}>{t(doc.titleKey)}</h4>
                      <p className={styles.docDesc}>{t(doc.descKey)}</p>
                      <div className={styles.docTags}>
                        {doc.tags.map(tag => (
                          <Tag key={tag} className={styles.docTag}>
                            {tag}
                          </Tag>
                        ))}
                      </div>
                    </div>
                  </Card>
                </Col>
              ))}
            </Row>
          </PageCard>
        ))
      ) : (
        <div className={styles.emptyResult}>
          <Empty description={t('未找到相关文档')} />
        </div>
      )}
    </div>
  );
}
