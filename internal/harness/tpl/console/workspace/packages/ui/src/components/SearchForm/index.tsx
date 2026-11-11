import {
  Button,
  Col,
  DatePicker,
  Form,
  Input,
  Row,
  Select,
  type FormInstance,
  type FormProps,
} from 'antd';
import { clsx } from 'clsx';
import { type FC, type ReactNode, useState } from 'react';
import { DownOutlined, UpOutlined, SearchOutlined, ReloadOutlined } from '@ant-design/icons';
import styles from './styles.module.scss';

export interface SearchFormField {
  /** 字段名 */
  name: string;
  /** 标签 */
  label: string;
  /** 字段类型 */
  type: 'input' | 'select' | 'date' | 'dateRange' | 'custom';
  /** 占位符 */
  placeholder?: string;
  /** Select 选项 */
  options?: { label: string; value: string | number }[];
  /** 自定义渲染 */
  render?: () => ReactNode;
  /** 栅格占比 */
  span?: number;
}

export interface SearchFormProps extends Omit<FormProps, 'form' | 'onFinish'> {
  /** 表单实例 */
  form?: FormInstance;
  /** 字段配置 */
  fields: SearchFormField[];
  /** 搜索回调 */
  onSearch?: (values: Record<string, unknown>) => void;
  /** 重置回调 */
  onReset?: () => void;
  /** 自定义类名 */
  className?: string;
  /** 默认展示的字段数量 */
  defaultVisibleCount?: number;
  /** 是否显示展开/收起按钮 */
  showExpand?: boolean;
  /** 是否正在加载 */
  loading?: boolean;
}

const { RangePicker } = DatePicker;

/**
 * 搜索表单组件
 * 用于列表页面的搜索筛选
 */
export const SearchForm: FC<SearchFormProps> = ({
  form: propForm,
  fields,
  onSearch,
  onReset,
  className,
  defaultVisibleCount = 3,
  showExpand = true,
  loading = false,
  ...props
}) => {
  const [form] = Form.useForm(propForm);
  const [expanded, setExpanded] = useState(false);

  const visibleFields = expanded || !showExpand ? fields : fields.slice(0, defaultVisibleCount);
  const showExpandButton = showExpand && fields.length > defaultVisibleCount;

  const handleSearch = () => {
    const values = form.getFieldsValue();
    onSearch?.(values);
  };

  const handleReset = () => {
    form.resetFields();
    onReset?.();
  };

  const renderField = (field: SearchFormField) => {
    switch (field.type) {
      case 'input':
        return <Input placeholder={field.placeholder || `请输入${field.label}`} allowClear />;
      case 'select':
        return (
          <Select
            placeholder={field.placeholder || `请选择${field.label}`}
            options={field.options}
            allowClear
          />
        );
      case 'date':
        return (
          <DatePicker
            placeholder={field.placeholder || `请选择${field.label}`}
            style={{ width: '100%' }}
          />
        );
      case 'dateRange':
        return <RangePicker style={{ width: '100%' }} />;
      case 'custom':
        return field.render?.();
      default:
        return null;
    }
  };

  return (
    <Form form={form} className={clsx(styles.searchForm, className)} {...props}>
      <Row gutter={[16, 16]}>
        {visibleFields.map(field => (
          <Col key={field.name} span={field.span || 8}>
            <Form.Item name={field.name} label={field.label} className={styles.formItem}>
              {renderField(field)}
            </Form.Item>
          </Col>
        ))}
        <Col span={8} className={styles.actions}>
          <Button type="primary" icon={<SearchOutlined />} onClick={handleSearch} loading={loading}>
            搜索
          </Button>
          <Button icon={<ReloadOutlined />} onClick={handleReset}>
            重置
          </Button>
          {showExpandButton && (
            <Button type="link" onClick={() => setExpanded(!expanded)}>
              {expanded ? (
                <>
                  收起 <UpOutlined />
                </>
              ) : (
                <>
                  展开 <DownOutlined />
                </>
              )}
            </Button>
          )}
        </Col>
      </Row>
    </Form>
  );
};

export default SearchForm;
