import React, { useState, useEffect } from 'react';
import { 
  Card, Table, Button, Modal, Form, Input, InputNumber, Select, 
  Space, Tag, Spin, Alert, Divider, Popconfirm, Tooltip,
  Alert, Badge, Switch, DatePicker, Upload
} from 'antd';
import {
  PlusOutlined, EditOutlined, DeleteOutlined, ReloadOutlined,
  SettingOutlined, EyeOutlined, UserOutlined, DeleteOutlined,
  DownloadOutlined, KeyOutlined, CheckCircleOutlined, CloseCircleOutlined,
  ClockCircleOutlined, DollarOutlined, FileTextOutlined
} from '@ant-design/icons';
import { useTranslation } from 'react-i18next';
import { 
  useCustomers, useCreateCustomer, useUpdateCustomer, useDeleteCustomer,
  useRenewCustomer, useBlockCustomer, useUnblockCustomer,
  useAddCustomerTunnel, usePlans
} from '@hooks/useData';
import { type Customer, type Plan, type CustomerTunnel } from '@types';
import { formatBytes, formatDate, formatRelativeTime } from '@utils/format';
import styles from './Customers.module.css';

const { Item } = Menu;

const Customers: React.FC = () => {
  const { t } = useTranslation();
  const [selectedCustomer, setSelectedCustomer] = useState<Customer | null>(null);
  const [modalVisible, setModalVisible] = useState(false);
  const [tunnelModalVisible, setTunnelModalVisible] = useState(false);
  const [form] = Form.useForm();
  const [tunnelForm] = Form.useForm();
  const [searchText, setSearchText] = useState('');
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(20);
  
  const { customers, loading, pagination, refetch } = useCustomers({ page, page_size: pageSize, search: searchText });
  const { plans } = usePlans();
  
  const [createCustomer] = useCreateCustomer();
  const [updateCustomer] = useUpdateCustomer();
  const [deleteCustomer] = useDeleteCustomer();
  const [renewCustomer] = useRenewCustomer();
  const [blockCustomer] = useBlockCustomer();
  const [unblockCustomer] = useUnblockCustomer();
  const [addCustomerTunnel] = useAddCustomerTunnel();

  const columns = [
    { title: 'نام', dataIndex: 'name', key: 'name', width: 150 },
    { title: 'ایمیل', dataIndex: 'email', key: 'email', width: 180 },
    { title: 'پلن', dataIndex: 'plan', key: 'plan', width: 120, render: (val: any) => val?.name || '-' },
    { title: 'وضعیت', key: 'status', width: 100, render: (_, record: Customer) => (
      <Space>
        <Tag color={record.is_active ? 'success' : 'error'}>
          {record.is_active ? 'فعال' : 'غیرفعال'}
        </Tag>
        {record.is_blocked && <Tag color="error">مسدود</Tag>}
        {record.is_expired && <Tag color="warning">منقضی</Tag>}
      </Space>
    )},
    { title: 'انقضا', dataIndex: 'expires_at', key: 'expires', width: 130, render: (v: string) => v ? new Date(v).toLocaleDateString('fa-IR') : 'نامحدود' },
    { title: 'ترافیک', key: 'traffic', width: 150, render: (_, record: Customer) => (
      record.traffic_limit > 0 ? `${formatBytes(record.traffic_used)} / ${formatBytes(record.traffic_limit)}` : `${formatBytes(record.traffic_used)} / نامحدود`
    )},
    { title: 'سرعت', dataIndex: 'speed_limit', key: 'speed', width: 100, render: (v: number) => v ? `${v} Mbps` : 'نامحدود' },
    { title: 'اتصالات', dataIndex: 'max_conns', key: 'conns', width: 80, render: (v: number) => v || 'نامحدود' },
    { title: 'آخرین ورود', dataIndex: 'last_login_at', key: 'last_login', width: 150, render: (v: string) => v ? formatRelativeTime(v) : 'هرگز' },
    { title: 'اکشن‌ها', key: 'actions', width: 200, fixed: 'right', render: (_, record: Customer) => (
      <Space size="small">
        <Button type="link" icon={<EyeOutlined />} size="small" onClick={() => viewCustomer(record)} />
        <Button type="link" icon={<SettingOutlined />} size="small" onClick={() => editCustomer(record)} />
        <Dropdown overlay={({ items: [
          { label: 'تمدید اشتراک', key: 'renew', icon: <ClockCircleOutlined />, onClick: () => renewModal(record) },
          { label: record.is_blocked ? 'رفع مسدودی' : 'مسدود کردن', key: 'block', icon: record.is_blocked ? <CheckCircleOutlined /> : <CloseCircleOutlined />, onClick: () => toggleBlock(record) },
          { label: 'لینک اشتراک', key: 'sub', icon: <KeyOutlined />, onClick: () => showSubLink(record) },
          { label: 'تونل‌ها', key: 'tunnels', icon: <LinkOutlined />, onClick: () => viewTunnels(record) },
          { type: 'divider' },
          { label: 'حذف', key: 'delete', icon: <DeleteOutlined />, danger: true, onClick: () => confirmDelete(record) },
        ]} trigger={['click']}>
          <Button type="link" icon={<SettingOutlined />} size="small" />
        </Dropdown>
      </Space>
    )},
  ];

  return (
    <div className={styles.customersPage}>
      <div className={styles.pageHeader}>
        <div>
          <h1>مشتریان</h1>
          <p style={{ color: '#8c8c8c', margin: '4px 0 0' }}>مدیریت مشتریان، پلن‌ها و اشتراک‌ها</p>
        </div>
        <Space>
          <Button icon={<ReloadOutlined />} onClick={refetch} loading={loading} />
          <Button icon={<PlusOutlined />} onClick={() => openCreateModal()} type="primary">
            مشتری جدید
          </Button>
        </Space>
      </div>

      <Card bordered={false}>
        <Table
          columns={columns}
          dataSource={customers}
          loading={loading}
          rowKey="id"
          pagination={{ 
            current: page, 
            pageSize, 
            onChange: (p, s) => { setPage(p); setPageSize(s); },
            showSizeChanger: true, 
            showTotal: (total) => `مجموع ${total} مشتری` 
          }}
          scroll={{ x: 1400 }}
        />
      </Card>

      {/* Modals would be implemented here */}
    </div>
  );
};

export default Customers;