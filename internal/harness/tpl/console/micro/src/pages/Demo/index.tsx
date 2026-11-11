import { useState } from 'react';
import { Button, Space, Tag, message, Modal } from 'antd';
import {
  PlusOutlined,
  EditOutlined,
  DeleteOutlined,
  ExportOutlined,
} from '@ant-design/icons';
import {
  PageCard,
  ProTable,
  SearchForm,
  type ProTableColumn,
  type SearchFormField,
} from '@nexus/ui';
import styles from './styles.module.scss';

interface DataItem {
  id: string;
  name: string;
  code: string;
  status: 'active' | 'inactive';
  type: string;
  createdAt: string;
  updatedAt: string;
}

// 模拟数据
const mockData: DataItem[] = Array.from({ length: 50 }, (_, i) => ({
  id: String(i + 1),
  name: `Demo ${i + 1}`,
  code: `CODE-${String(i + 1).padStart(4, '0')}`,
  status: i % 3 === 0 ? 'inactive' : 'active',
  type: ['类型A', '类型B', '类型C'][i % 3],
  createdAt: new Date(Date.now() - i * 86400000).toISOString(),
  updatedAt: new Date(Date.now() - i * 43200000).toISOString(),
}));

// 搜索表单字段配置
const searchFields: SearchFormField[] = [
  {
    name: 'name',
    label: '名称',
    type: 'input',
    placeholder: '请输入名称',
  },
  {
    name: 'code',
    label: '编码',
    type: 'input',
    placeholder: '请输入编码',
  },
  {
    name: 'status',
    label: '状态',
    type: 'select',
    options: [
      { label: '全部', value: '' },
      { label: '启用', value: 'active' },
      { label: '禁用', value: 'inactive' },
    ],
  },
  {
    name: 'type',
    label: '类型',
    type: 'select',
    options: [
      { label: '全部', value: '' },
      { label: '类型A', value: '类型A' },
      { label: '类型B', value: '类型B' },
      { label: '类型C', value: '类型C' },
    ],
  },
  {
    name: 'dateRange',
    label: '创建时间',
    type: 'dateRange',
  },
];

export default function DemoPage() {
  const [data, setData] = useState<DataItem[]>(mockData);
  const [loading, setLoading] = useState(false);
  const [selectedRowKeys, setSelectedRowKeys] = useState<React.Key[]>([]);
  const [messageApi, contextHolder] = message.useMessage();

  // 表格列配置
  const columns: ProTableColumn<DataItem>[] = [
    {
      title: 'ID',
      dataIndex: 'id',
      width: 80,
      fixed: 'left',
    },
    {
      title: '名称',
      dataIndex: 'name',
      width: 150,
    },
    {
      title: '编码',
      dataIndex: 'code',
      width: 120,
    },
    {
      title: '类型',
      dataIndex: 'type',
      width: 100,
      render: (type: string) => <Tag color="blue">{type}</Tag>,
    },
    {
      title: '状态',
      dataIndex: 'status',
      width: 100,
      render: (status: string) => (
        <Tag color={status === 'active' ? 'success' : 'default'}>
          {status === 'active' ? '启用' : '禁用'}
        </Tag>
      ),
    },
    {
      title: '创建时间',
      dataIndex: 'createdAt',
      width: 180,
      render: (date: string) => new Date(date).toLocaleString(),
    },
    {
      title: '更新时间',
      dataIndex: 'updatedAt',
      width: 180,
      render: (date: string) => new Date(date).toLocaleString(),
    },
    {
      title: '操作',
      key: 'action',
      width: 180,
      fixed: 'right',
      render: (_: unknown, record: DataItem) => (
        <Space>
          <a onClick={() => handleView(record)}>查看</a>
          <a onClick={() => handleEdit(record)}>编辑</a>
          <a style={{ color: '#ff4d4f' }} onClick={() => handleDelete(record)}>
            删除
          </a>
        </Space>
      ),
    },
  ];

  // 搜索处理
  const handleSearch = (values: Record<string, unknown>) => {
    setLoading(true);
    console.log('搜索条件:', values);
    // 模拟搜索延迟
    setTimeout(() => {
      messageApi.success('搜索完成');
      setLoading(false);
    }, 500);
  };

  // 新建处理
  const handleAdd = () => {
    messageApi.info('点击了新建按钮');
  };

  // 查看处理
  const handleView = (record: DataItem) => {
    Modal.info({
      title: '查看详情',
      content: (
        <div>
          <p><strong>ID:</strong> {record.id}</p>
          <p><strong>名称:</strong> {record.name}</p>
          <p><strong>编码:</strong> {record.code}</p>
          <p><strong>类型:</strong> {record.type}</p>
          <p><strong>状态:</strong> {record.status === 'active' ? '启用' : '禁用'}</p>
        </div>
      ),
    });
  };

  // 编辑处理
  const handleEdit = (record: DataItem) => {
    messageApi.info(`编辑: ${record.name}`);
  };

  // 删除处理
  const handleDelete = (record: DataItem) => {
    Modal.confirm({
      title: '确认删除',
      content: `确定要删除 "${record.name}" 吗？`,
      okText: '确认',
      cancelText: '取消',
      okType: 'danger',
      onOk: () => {
        setData(prev => prev.filter(item => item.id !== record.id));
        messageApi.success('删除成功');
      },
    });
  };

  // 批量删除
  const handleBatchDelete = () => {
    if (selectedRowKeys.length === 0) {
      messageApi.warning('请先选择要删除的数据');
      return;
    }
    Modal.confirm({
      title: '确认批量删除',
      content: `确定要删除选中的 ${selectedRowKeys.length} 条数据吗？`,
      okText: '确认',
      cancelText: '取消',
      okType: 'danger',
      onOk: () => {
        setData(prev => prev.filter(item => !selectedRowKeys.includes(item.id)));
        setSelectedRowKeys([]);
        messageApi.success('批量删除成功');
      },
    });
  };

  // 导出处理
  const handleExport = () => {
    messageApi.success('导出成功');
  };

  return (
    <div className={styles.page} style={{ display: 'flex', flexDirection: 'column', gap: 16 }}>
      {contextHolder}

      {/* 搜索表单 */}
      <PageCard>
        <SearchForm fields={searchFields} onSearch={handleSearch} />
      </PageCard>

      {/* 数据表格 */}
      <PageCard>
        <ProTable<DataItem>
          columns={columns}
          dataSource={data}
          loading={loading}
          scroll={{ x: 1200 }}
          rowSelection={{
            selectedRowKeys,
            onChange: setSelectedRowKeys,
          }}
          toolbarRender={() => (
            <Space>
              <Button type="primary" icon={<PlusOutlined />} onClick={handleAdd}>
                新建
              </Button>
              <Button icon={<EditOutlined />} disabled={selectedRowKeys.length !== 1}>
                编辑
              </Button>
              <Button
                danger
                icon={<DeleteOutlined />}
                disabled={selectedRowKeys.length === 0}
                onClick={handleBatchDelete}
              >
                批量删除
              </Button>
              <Button icon={<ExportOutlined />} onClick={handleExport}>
                导出
              </Button>
            </Space>
          )}
          pagination={{
            total: data.length,
            pageSize: 10,
            showSizeChanger: true,
            showQuickJumper: true,
            showTotal: total => `共 ${total} 条`,
          }}
        />
      </PageCard>
    </div>
  );
}
