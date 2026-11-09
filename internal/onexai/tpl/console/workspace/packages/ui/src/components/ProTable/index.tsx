import { Table, type TableProps, type TableColumnType } from 'antd';
import { clsx } from 'clsx';
import type { ReactNode } from 'react';
import styles from './styles.module.scss';

export interface ProTableColumn<T> extends TableColumnType<T> {
  /** 是否可搜索 */
  searchable?: boolean;
  /** 是否可导出 */
  exportable?: boolean;
  /** 值枚举 */
  valueEnum?: Record<string | number, { text: string; status?: string }>;
}

export interface ProTableProps<T> extends Omit<TableProps<T>, 'columns'> {
  /** 列配置 */
  columns: ProTableColumn<T>[];
  /** 工具栏 */
  toolbarRender?: () => ReactNode;
  /** 自定义类名 */
  className?: string;
  /** 是否显示边框 */
  bordered?: boolean;
}

/**
 * 高级表格组件
 * 基于 Ant Design Table 封装，提供更多业务功能
 */
export function ProTable<T extends Record<string, unknown>>({
  columns,
  toolbarRender,
  className,
  bordered = false,
  ...props
}: ProTableProps<T>) {
  // 处理列配置，支持 valueEnum
  const processedColumns = columns.map(col => {
    if (col.valueEnum && !col.render) {
      return {
        ...col,
        render: (value: string | number) => {
          const enumItem = col.valueEnum?.[value];
          return enumItem?.text || value;
        },
      };
    }
    return col;
  });

  return (
    <div className={clsx(styles.proTable, className)}>
      {toolbarRender && <div className={styles.toolbar}>{toolbarRender()}</div>}
      <Table<T>
        columns={processedColumns as TableColumnType<T>[]}
        bordered={bordered}
        rowKey="id"
        {...props}
      />
    </div>
  );
}

export default ProTable;
