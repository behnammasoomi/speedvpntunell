import React, { useState } from 'react';
import {
  Card, Table, Button, Modal, Form, Input, InputNumber, Select,
  Space, Tag, Alert, Dropdown, Descriptions, Row, Col, Switch,
} from 'antd';
import type { ColumnsType } from 'antd/es/table';
import type { MenuProps } from 'antd';
import {
  PlusOutlined, DeleteOutlined, ReloadOutlined,
  SettingOutlined, EyeOutlined, KeyOutlined, LinkOutlined,
  ClockCircleOutlined, CheckCircleOutlined, CloseCircleOutlined,
  SearchOutlined,
} from '@ant-design/icons';
import {
  useCustomers, useCreateCustomer, useUpdateCustomer, useDeleteCustomer,
  useRenewCustomer, useBlockCustomer, useUnblockCustomer, useCustomerTunnels, usePlans,
} from '@hooks/useData';
import type { Customer } from '@types';
import { formatBytes, formatRelativeTime } from '@utils/format';
import styles from './Customers.module.css';

const Customers: React.FC = () => {
  const [selectedCustomer, setSelectedCustomer] = useState<Customer | null>(null);
  const [modalVisible, setModalVisible] = useState(false);
  const [modalMode, setModalMode] = useState<'create' | 'edit'>('create');
  const [renewModalVisible, setRenewModalVisible] = useState(false);
  const [tunnelsModalVisible, setTunnelsModalVisible] = useState(false);
  const [subModalVisible, setSubModalVisible] = useState(false);
  const [subUrl, setSubUrl] = useState('');
  const [form] = Form.useForm();
  const [renewForm] = Form.useForm();
  const [searchText, setSearchText] = useState('');
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(20);

  const { customers, loading, refetch } = useCustomers({ page, page_size: pageSize, search: searchText });
  const { plans } = usePlans();
  const { tunnels: customerTunnels, loading: tunnelsLoading } = useCustomerTunnels(
    tunnelsModalVisible ? selectedCustomer?.id : undefined
  );

  const { execute: createCustomer } = useCreateCustomer();
  const { execute: updateCustomer } = useUpdateCustomer();
  const { execute: deleteCustomer } = useDeleteCustomer();
  const { execute: renewCustomer } = useRenewCustomer();
  const { execute: blockCustomer } = useBlockCustomer();
  const { execute: unblockCustomer } = useUnblockCustomer();

  const openCreateModal = () => {
    form.resetFields();
    form.setFieldsValue({
      is_active: true,
      traffic_limit: 0,
      speed_limit: 0,
      max_conns: 0,
    });
    setSelectedCustomer(null);
    setModalMode('create');
    setModalVisible(true);
  };

  const editCustomer = (customer: Customer) => {
    setSelectedCustomer(customer);
    form.setFieldsValue({
      name: customer.name,
      email: customer.email,
      phone: customer.phone,
      telegram_id: customer.telegram_id,
      plan_id: customer.plan_id,
      expires_at: customer.expires_at ? customer.expires_at.slice(0, 10) : '',
      traffic_limit: customer.traffic_limit,
      speed_limit: customer.speed_limit,
      max_conns: customer.max_conns,
      is_active: customer.is_active,
      notes: customer.notes,
    });
    setModalMode('edit');
    setModalVisible(true);
  };

  const viewCustomer = (customer: Customer) => {
    Modal.info({
      title: `اطلاعات مشتری: ${customer.name}`,
      width: 620,
      content: (
        <Descriptions column={1} size="small" style={{ marginTop: 12 }}>
          <Descriptions.Item label="شناسه">{customer.id}</Descriptions.Item>
          <Descriptions.Item label="ایمیل">{customer.email || '-'}</Descriptions.Item>
          <Descriptions.Item label="تلفن">{customer.phone || '-'}</Descriptions.Item>
          <Descriptions.Item label="پلن">{customer.plan?.name || '-'}</Descriptions.Item>
          <Descriptions.Item label="انقضا">
            {customer.expires_at ? new Date(customer.expires_at).toLocaleDateString('fa-IR') : 'نامحدود'}
          </Descriptions.Item>
          <Descriptions.Item label="ترافیک">
            {formatBytes(customer.traffic_used)}
            {customer.traffic_limit > 0 ? ` / ${formatBytes(customer.traffic_limit)}` : ' / نامحدود'}
          </Descriptions.Item>
          <Descriptions.Item label="وضعیت">
            <Space>
              <Tag color={customer.is_active ? 'success' : 'error'}>{customer.is_active ? 'فعال' : 'غیرفعال'}</Tag>
              {customer.is_blocked && <Tag color="error">مسدود</Tag>}
              {customer.is_expired && <Tag color="warning">منقضی</Tag>}
            </Space>
          </Descriptions.Item>
          <Descriptions.Item label="یادداشت">{customer.notes || '-'}</Descriptions.Item>
        </Descriptions>
      ),
    });
  };

  const confirmDelete = (customer: Customer) => {
    Modal.confirm({
      title: 'حذف مشتری',
      content: `آیا مطمئن هستید که می‌خواهید مشتری «${customer.name}» حذف شود؟`,
      okText: 'حذف',
      okType: 'danger',
      cancelText: 'انصراف',
      onOk: async () => {
        try {
          await deleteCustomer(customer.id);
          refetch();
        } catch {
          // handled by hook
        }
      },
    });
  };

  const toggleBlock = async (customer: Customer) => {
    try {
      if (customer.is_blocked) await unblockCustomer(customer.id);
      else await blockCustomer(customer.id);
      refetch();
    } catch {
      // handled by hook
    }
  };

  const renewModal = (customer: Customer) => {
    setSelectedCustomer(customer);
    renewForm.setFieldsValue({ days: 30 });
    setRenewModalVisible(true);
  };

  const showSubLink = (customer: Customer) => {
    setSelectedCustomer(customer);
    setSubUrl(customer.sub_url || '');
    setSubModalVisible(true);
  };

  const viewTunnels = (customer: Customer) => {
    setSelectedCustomer(customer);
    setTunnelsModalVisible(true);
  };

  const handleSubmit = async (values: any) => {
    try {
      const payload = {
        name: values.name,
        email: values.email || '',
        phone: values.phone || '',
        telegram_id: values.telegram_id ? Number(values.telegram_id) : undefined,
        plan_id: values.plan_id || '',
        expires_at: values.expires_at ? new Date(values.expires_at).toISOString() : '',
        traffic_limit: Number(values.traffic_limit ?? 0),
        speed_limit: Number(values.speed_limit ?? 0),
        max_conns: Number(values.max_conns ?? 0),
        is_active: values.is_active !== false,
        notes: values.notes || '',
      };
      if (modalMode === 'create') {
        await createCustomer({
          ...payload,
          traffic_used: 0,
          is_expired: false,
          is_blocked: false,
          sub_token: '',
          sub_url: '',
        });
      } else if (selectedCustomer) {
        await updateCustomer({ id: selectedCustomer.id, data: payload });
      }
      setModalVisible(false);
      form.resetFields();
      refetch();
    } catch {
      // handled by hook / validation
    }
  };

  const handleRenew = async () => {
    try {
      const values = await renewForm.validateFields();
      if (selectedCustomer) {
        await renewCustomer({ id: selectedCustomer.id, days: Number(values.days) });
        setRenewModalVisible(false);
        refetch();
      }
    } catch {
      // handled
    }
  };

  const columns: ColumnsType<Customer> = [
    { title: 'نام', dataIndex: 'name', key: 'name', width: 150 },
    { title: 'ایمیل', dataIndex: 'email', key: 'email', width: 180 },
    {
      title: 'پلن',
      dataIndex: 'plan',
      key: 'plan',
      width: 120,
      render: (_: unknown, record: Customer) => record.plan?.name || '-',
    },
    {
      title: 'وضعیت',
      key: 'status',
      width: 150,
      render: (_: unknown, record: Customer) => (
        <Space size={4}>
          <Tag color={record.is_blocked ? 'error' : record.is_active ? 'success' : 'default'}>
            {record.is_blocked ? 'مسدود' : record.is_active ? 'فعال' : 'غیرفعال'}
          </Tag>
          {record.is_expired && <Tag color="warning">منقضی</Tag>}
        </Space>
      ),
    },
    {
      title: 'انقضا',
      dataIndex: 'expires_at',
      key: 'expires',
      width: 130,
      render: (v: string) => (v ? new Date(v).toLocaleDateString('fa-IR') : 'نامحدود'),
    },
    {
      title: 'ترافیک',
      key: 'traffic',
      width: 170,
      render: (_: unknown, record: Customer) => (
        record.traffic_limit > 0
          ? `${formatBytes(record.traffic_used)} / ${formatBytes(record.traffic_limit)}`
          : `${formatBytes(record.traffic_used)} / نامحدود`
      ),
    },
    {
      title: 'سرعت',
      dataIndex: 'speed_limit',
      key: 'speed',
      width: 100,
      render: (v: number) => (v ? `${v} Mbps` : 'نامحدود'),
    },
    {
      title: 'اتصالات',
      dataIndex: 'max_conns',
      key: 'conns',
      width: 90,
      render: (v: number) => v || 'نامحدود',
    },
    {
      title: 'آخرین ورود',
      dataIndex: 'last_login_at',
      key: 'last_login',
      width: 150,
      render: (v: string) => (v ? formatRelativeTime(v) : 'هرگز'),
    },
    {
      title: 'اکشن‌ها',
      key: 'actions',
      width: 160,
      fixed: 'right',
      render: (_: unknown, record: Customer) => {
        const menuItems: MenuProps['items'] = [
          { label: 'تمدید اشتراک', key: 'renew', icon: <ClockCircleOutlined />, onClick: () => renewModal(record) },
          {
            label: record.is_blocked ? 'رفع مسدودی' : 'مسدود کردن',
            key: 'block',
            icon: record.is_blocked ? <CheckCircleOutlined /> : <CloseCircleOutlined />,
            onClick: () => toggleBlock(record),
          },
          { label: 'لینک اشتراک', key: 'sub', icon: <KeyOutlined />, onClick: () => showSubLink(record) },
          { label: 'تونل‌ها', key: 'tunnels', icon: <LinkOutlined />, onClick: () => viewTunnels(record) },
          { type: 'divider' },
          { label: 'حذف', key: 'delete', icon: <DeleteOutlined />, danger: true, onClick: () => confirmDelete(record) },
        ];
        return (
          <Space size="small">
            <Button type="link" icon={<EyeOutlined />} size="small" onClick={() => viewCustomer(record)} />
            <Button type="link" icon={<SettingOutlined />} size="small" onClick={() => editCustomer(record)} />
            <Dropdown trigger={['click']} menu={{ items: menuItems }}>
              <Button type="link" icon={<SettingOutlined />} size="small" />
            </Dropdown>
          </Space>
        );
      },
    },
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
          <Button icon={<PlusOutlined />} onClick={openCreateModal} type="primary">
            مشتری جدید
          </Button>
        </Space>
      </div>

      <div style={{ marginBottom: 16 }}>
        <Input.Search
          placeholder="جستجوی مشتری..."
          value={searchText}
          onChange={e => { setSearchText(e.target.value); setPage(1); }}
          style={{ width: 300 }}
          allowClear
          enterButton={<SearchOutlined />}
        />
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
            showTotal: total => `مجموع ${total} مشتری`,
          }}
          scroll={{ x: 1400 }}
        />
      </Card>

      <Modal
        title={modalMode === 'create' ? 'مشتری جدید' : 'ویرایش مشتری'}
        open={modalVisible}
        onOk={() => form.validateFields().then(handleSubmit).catch(() => {})}
        onCancel={() => { setModalVisible(false); form.resetFields(); }}
        width={640}
        destroyOnClose
      >
        <Form form={form} layout="vertical">
          <Row gutter={16}>
            <Col span={12}>
              <Form.Item name="name" label="نام" rules={[{ required: true, message: 'نام الزامی است' }]}>
                <Input placeholder="نام مشتری" />
              </Form.Item>
            </Col>
            <Col span={12}>
              <Form.Item name="email" label="ایمیل" rules={[{ type: 'email', message: 'ایمیل نامعتبر' }]}>
                <Input placeholder="email@example.com" />
              </Form.Item>
            </Col>
            <Col span={12}>
              <Form.Item name="phone" label="تلفن">
                <Input placeholder="0912..." />
              </Form.Item>
            </Col>
            <Col span={12}>
              <Form.Item name="telegram_id" label="آیدی تلگرام">
                <InputNumber style={{ width: '100%' }} />
              </Form.Item>
            </Col>
            <Col span={12}>
              <Form.Item name="plan_id" label="پلن">
                <Select placeholder="انتخاب پلن" allowClear style={{ width: '100%' }}>
                  {plans.map(p => (
                    <Select.Option key={p.id} value={p.id}>{p.name}</Select.Option>
                  ))}
                </Select>
              </Form.Item>
            </Col>
            <Col span={12}>
              <Form.Item name="expires_at" label="تاریخ انقضا (خالی = نامحدود)">
                <Input type="date" />
              </Form.Item>
            </Col>
            <Col span={8}>
              <Form.Item name="traffic_limit" label="سقف ترافیک (بایت، 0=نامحدود)">
                <InputNumber min={0} style={{ width: '100%' }} />
              </Form.Item>
            </Col>
            <Col span={8}>
              <Form.Item name="speed_limit" label="محدودیت سرعت (Mbps، 0=نامحدود)">
                <InputNumber min={0} style={{ width: '100%' }} />
              </Form.Item>
            </Col>
            <Col span={8}>
              <Form.Item name="max_conns" label="حداکثر اتصال (0=نامحدود)">
                <InputNumber min={0} style={{ width: '100%' }} />
              </Form.Item>
            </Col>
            <Col span={24}>
              <Form.Item name="notes" label="یادداشت">
                <Input.TextArea rows={2} />
              </Form.Item>
            </Col>
          </Row>
          <Form.Item name="is_active" valuePropName="checked">
            <Switch checkedChildren="فعال" unCheckedChildren="غیرفعال" />
          </Form.Item>
        </Form>
      </Modal>

      <Modal
        title="تمدید اشتراک"
        open={renewModalVisible}
        onOk={handleRenew}
        onCancel={() => setRenewModalVisible(false)}
        destroyOnClose
      >
        <p>مشتری: <strong>{selectedCustomer?.name}</strong></p>
        <Form form={renewForm} layout="vertical">
          <Form.Item name="days" label="مدت تمدید (روز)" rules={[{ required: true }]}>
            <InputNumber min={1} max={3650} style={{ width: '100%' }} />
          </Form.Item>
        </Form>
      </Modal>

      <Modal
        title="لینک اشتراک"
        open={subModalVisible}
        onCancel={() => setSubModalVisible(false)}
        footer={null}
        destroyOnClose
      >
        {subUrl ? (
          <Input.TextArea value={subUrl} readOnly rows={3} />
        ) : (
          <Alert type="warning" showIcon message="لینک اشتراکی برای این مشتری ثبت نشده است." />
        )}
      </Modal>

      <Modal
        title={`تونل‌های مشتری: ${selectedCustomer?.name || ''}`}
        open={tunnelsModalVisible}
        onCancel={() => setTunnelsModalVisible(false)}
        footer={null}
        width={720}
        destroyOnClose
      >
        <Table
          loading={tunnelsLoading}
          rowKey="id"
          dataSource={customerTunnels}
          pagination={false}
          size="small"
          locale={{ emptyText: 'هیچ تونلی به این مشتری اختصاص نیافته است' }}
          columns={[
            { title: 'تونل', dataIndex: 'tunnel_id', key: 'tunnel_id' },
            { title: 'ایمیل', dataIndex: 'email', key: 'email' },
            {
              title: 'وضعیت',
              dataIndex: 'is_active',
              key: 'is_active',
              render: (v: boolean) => <Tag color={v ? 'success' : 'default'}>{v ? 'فعال' : 'غیرفعال'}</Tag>,
            },
            {
              title: 'انقضا',
              dataIndex: 'expires_at',
              key: 'expires_at',
              render: (v: string) => (v ? new Date(v).toLocaleDateString('fa-IR') : 'نامحدود'),
            },
            {
              title: 'ترافیک',
              dataIndex: 'traffic_limit',
              key: 'traffic_limit',
              render: (v: number) => (v ? formatBytes(v) : 'نامحدود'),
            },
          ]}
        />
      </Modal>
    </div>
  );
};

export default Customers;
