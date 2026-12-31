import React, { useState } from 'react';
import {
  Card, Table, Button, Modal, Form, Input, InputNumber, Select,
  Space, Tag, Dropdown, Alert, Avatar, Switch, Descriptions,
} from 'antd';
import type { ColumnsType } from 'antd/es/table';
import type { MenuProps } from 'antd';
import {
  PlusOutlined, DeleteOutlined, ReloadOutlined,
  SettingOutlined, EyeOutlined, CodeOutlined, SearchOutlined,
} from '@ant-design/icons';
import { useTranslation } from 'react-i18next';
import {
  useNodes, useCreateNode, useUpdateNode, useDeleteNode,
  useGenerateNodeToken, useInstallViaSSH,
} from '@hooks/useData';
import type { Node } from '@types';
import { formatBytes, formatDuration } from '@utils/format';
import styles from './Nodes.module.css';

const Nodes: React.FC = () => {
  const { t } = useTranslation();
  const [selectedNode, setSelectedNode] = useState<Node | null>(null);
  const [modalVisible, setModalVisible] = useState(false);
  const [modalMode, setModalMode] = useState<'create' | 'edit'>('create');
  const [form] = Form.useForm();
  const [sshModalVisible, setSshModalVisible] = useState(false);
  const [sshForm] = Form.useForm();
  const [searchText, setSearchText] = useState('');

  const { nodes, loading, refetch } = useNodes(true);
  const { execute: createNode } = useCreateNode();
  const { execute: updateNode } = useUpdateNode();
  const { execute: deleteNode } = useDeleteNode();
  const { execute: generateToken } = useGenerateNodeToken();
  const { execute: installViaSSH } = useInstallViaSSH();

  const handleSearch = (value: string) => {
    setSearchText(value);
  };

  const filteredNodes = nodes.filter(node =>
    node.name.toLowerCase().includes(searchText.toLowerCase()) ||
    node.public_ip.toLowerCase().includes(searchText.toLowerCase()) ||
    node.id.toLowerCase().includes(searchText.toLowerCase())
  );

  const openCreateModal = () => {
    form.resetFields();
    form.setFieldsValue({ enabled: true });
    setSelectedNode(null);
    setModalMode('create');
    setModalVisible(true);
  };

  const editNode = (node: Node) => {
    setSelectedNode(node);
    form.setFieldsValue({
      name: node.name,
      public_ip: node.public_ip,
      region: node.region || '',
      provider: node.provider || '',
      agent_url: node.agent_url || '',
      enabled: node.enabled,
    });
    setModalMode('edit');
    setModalVisible(true);
  };

  const viewNode = (node: Node) => {
    const m = node.metrics;
    Modal.info({
      title: `اطلاعات سرور: ${node.name}`,
      width: 640,
      content: (
        <Descriptions column={1} size="small" style={{ marginTop: 12 }}>
          <Descriptions.Item label="شناسه">{node.id}</Descriptions.Item>
          <Descriptions.Item label="آی‌پی عمومی">{node.public_ip}</Descriptions.Item>
          <Descriptions.Item label="وضعیت">
            <Tag color={node.online ? 'success' : 'error'}>{node.online ? 'آنلاین' : 'آفلاین'}</Tag>
          </Descriptions.Item>
          <Descriptions.Item label="آدرس ایجنت">{node.agent_url || '-'}</Descriptions.Item>
          <Descriptions.Item label="منطقه">{node.region || '-'}</Descriptions.Item>
          <Descriptions.Item label="ارائه‌دهنده">{node.provider || '-'}</Descriptions.Item>
          <Descriptions.Item label="تاخیر">{node.latency_ms ? `${node.latency_ms.toFixed(0)} ms` : '-'}</Descriptions.Item>
          {m && (
            <>
              <Descriptions.Item label="CPU">{(m.cpu_percent ?? 0).toFixed(1)}%</Descriptions.Item>
              <Descriptions.Item label="حافظه">{formatBytes(m.mem_used)} / {formatBytes(m.mem_total)}</Descriptions.Item>
              <Descriptions.Item label="دیسک">{formatBytes(m.disk_used)} / {formatBytes(m.disk_total)}</Descriptions.Item>
              <Descriptions.Item label="آپ‌تایم">{formatDuration(m.uptime_sec)}</Descriptions.Item>
              <Descriptions.Item label="ترافیک">{formatBytes(m.rx_bytes)} / {formatBytes(m.tx_bytes)}</Descriptions.Item>
            </>
          )}
          {node.last_error && <Descriptions.Item label="آخرین خطا">{node.last_error}</Descriptions.Item>}
        </Descriptions>
      ),
    });
  };

  const confirmDelete = (node: Node) => {
    Modal.confirm({
      title: 'حذف سرور',
      content: `آیا مطمئن هستید که می‌خواهید سرور "${node.name}" حذف شود؟ این عمل قابل بازگشت نیست.`,
      okText: 'حذف',
      okType: 'danger',
      cancelText: 'انصراف',
      onOk: async () => {
        try {
          await deleteNode(node.id);
          refetch();
        } catch {
          // Error handled in hook
        }
      },
    });
  };

  const handleGenerateToken = async (node: Node) => {
    try {
      const result = await generateToken(node.id);
      if (result) {
        Modal.info({
          title: 'توکن جدید',
          content: (
            <div>
              <p>توکن جدید برای سرور تولید شد:</p>
              <pre style={{ background: '#f5f5f5', padding: 12, borderRadius: 6, overflow: 'auto' }}>
                {result.token}
              </pre>
              <p style={{ color: '#faad14' }}>این توکن فقط یک بار نمایش داده می‌شود. آن را کپی کنید.</p>
            </div>
          ),
        });
      }
    } catch {
      // Error handled in hook
    }
  };

  const openSshModal = (node?: Node) => {
    if (node) {
      sshForm.setFieldsValue({ host: node.public_ip, node_name: node.name });
    } else {
      sshForm.resetFields();
    }
    setSshModalVisible(true);
  };

  const onNodeSubmit = async (values: any) => {
    try {
      if (modalMode === 'create') {
        await createNode({
          name: values.name,
          public_ip: values.public_ip,
          region: values.region || undefined,
          provider: values.provider || undefined,
          agent_url: values.agent_url || undefined,
        });
      } else if (selectedNode) {
        await updateNode({
          id: selectedNode.id,
          data: {
            name: values.name,
            public_ip: values.public_ip,
            region: values.region || '',
            provider: values.provider || '',
            agent_url: values.agent_url || '',
            enabled: values.enabled !== false,
          },
        });
      }
      setModalVisible(false);
      form.resetFields();
      refetch();
    } catch {
      // Error handled in hook
    }
  };

  const onSshSubmit = async (values: any) => {
    try {
      await installViaSSH({
        host: values.host,
        port: Number(values.port || 22),
        user: values.user,
        password: values.password || undefined,
        key_path: values.key_path || undefined,
        node_name: values.node_name,
      });
      setSshModalVisible(false);
      sshForm.resetFields();
      refetch();
    } catch {
      // Error handled in hook
    }
  };

  const columns: ColumnsType<Node> = [
    {
      title: t('name'),
      dataIndex: 'name',
      key: 'name',
      width: 200,
      render: (_: unknown, record: Node) => (
        <Space>
          <Avatar size={32} src={`https://ui-avatars.com/api/?name=${encodeURIComponent(record.name)}&background=1677ff&color=fff`} />
          <div>
            <div style={{ fontWeight: 500 }}>{record.name}</div>
            <div style={{ fontSize: 12, color: '#8c8c8c' }}>{record.id}</div>
          </div>
        </Space>
      ),
    },
    {
      title: t('status'),
      dataIndex: 'online',
      key: 'status',
      width: 100,
      render: (online: boolean) => (
        <Tag color={online ? 'success' : 'error'}>{online ? 'آنلاین' : 'آفلاین'}</Tag>
      ),
    },
    { title: t('ip'), dataIndex: 'public_ip', key: 'ip', width: 140 },
    {
      title: t('region'),
      dataIndex: 'region',
      key: 'region',
      width: 120,
      render: (val: string) => val || '-',
    },
    {
      title: t('provider'),
      dataIndex: 'provider',
      key: 'provider',
      width: 120,
      render: (val: string) => val || '-',
    },
    {
      title: t('latency'),
      dataIndex: 'latency_ms',
      key: 'latency',
      width: 100,
      render: (val: number) => (val ? `${val.toFixed(0)} ms` : '-'),
    },
    {
      title: t('last_seen'),
      dataIndex: 'last_seen',
      key: 'last_seen',
      width: 170,
      render: (val: string) => (val ? new Date(val).toLocaleString('fa-IR') : '-'),
    },
    {
      title: t('actions'),
      key: 'actions',
      width: 200,
      fixed: 'right',
      render: (_: unknown, record: Node) => {
        const menuItems: MenuProps['items'] = [
          { label: 'توکن جدید', key: 'token', icon: <SettingOutlined />, onClick: () => handleGenerateToken(record) },
          { label: 'نصب SSH', key: 'ssh', icon: <CodeOutlined />, onClick: () => openSshModal(record) },
          { type: 'divider' },
          { label: 'حذف', key: 'delete', icon: <DeleteOutlined />, danger: true, onClick: () => confirmDelete(record) },
        ];
        return (
          <Space size="small">
            <Button type="link" icon={<EyeOutlined />} size="small" onClick={() => viewNode(record)} />
            <Button type="link" icon={<SettingOutlined />} size="small" onClick={() => editNode(record)} />
            <Dropdown menu={{ items: menuItems }} trigger={['click']}>
              <Button type="link" icon={<SettingOutlined />} size="small" />
            </Dropdown>
          </Space>
        );
      },
    },
  ];

  return (
    <div className={styles.nodesPage}>
      <div className={styles.pageHeader}>
        <div>
          <h1>سرورها</h1>
          <p style={{ color: '#8c8c8c', margin: '4px 0 0' }}>مدیریت سرورهای خارجی و نظارت بر وضعیت آن‌ها</p>
        </div>
        <Space>
          <Button icon={<ReloadOutlined />} onClick={refetch} loading={loading} />
          <Button icon={<PlusOutlined />} onClick={openCreateModal} type="primary">
            اضافه کردن سرور
          </Button>
          <Button icon={<CodeOutlined />} onClick={() => openSshModal()}>
            نصب از طریق SSH
          </Button>
        </Space>
      </div>

      <div className={styles.searchBar}>
        <Space>
          <SearchOutlined style={{ marginLeft: 8, color: '#8c8c8c' }} />
          <Input.Search
            placeholder="جستجو بر اساس نام، IP یا ID..."
            value={searchText}
            onChange={e => handleSearch(e.target.value)}
            style={{ width: 300 }}
            enterButton
          />
        </Space>
      </div>

      <Card bordered={false}>
        <Table
          columns={columns}
          dataSource={filteredNodes}
          loading={loading}
          rowKey="id"
          pagination={{ pageSize: 20, showSizeChanger: true, showTotal: total => `مجموع ${total} سرور` }}
          scroll={{ x: 1300 }}
          rowClassName={(record: Node) => (record.online ? '' : 'node-offline-row')}
        />
      </Card>

      <Modal
        title={modalMode === 'create' ? 'افزودن سرور جدید' : 'ویرایش سرور'}
        open={modalVisible}
        onOk={() => form.validateFields().then(onNodeSubmit).catch(() => {})}
        onCancel={() => { setModalVisible(false); form.resetFields(); }}
        width={520}
        destroyOnClose
      >
        <Form form={form} layout="vertical" onFinish={onNodeSubmit}>
          <Form.Item name="name" label="نام سرور" rules={[{ required: true, message: 'نام سرور الزامی است' }]}>
            <Input placeholder="مثال: frankfurt-1" />
          </Form.Item>

          <Form.Item name="public_ip" label="IP عمومی" rules={[{ required: true, message: 'IP عمومی الزامی است' }]}>
            <Input placeholder="مثال: 185.100.200.50" />
          </Form.Item>

          <Form.Item name="region" label="منطقه">
            <Select placeholder="انتخاب منطقه" allowClear style={{ width: '100%' }}>
              <Select.Option value="iran">ایران</Select.Option>
              <Select.Option value="germany">آلمان</Select.Option>
              <Select.Option value="netherlands">هلند</Select.Option>
              <Select.Option value="france">فرانسه</Select.Option>
              <Select.Option value="usa">آمریکا</Select.Option>
              <Select.Option value="singapore">سنگاپور</Select.Option>
              <Select.Option value="dubai">دبی</Select.Option>
              <Select.Option value="turkey">ترکیه</Select.Option>
            </Select>
          </Form.Item>

          <Form.Item name="provider" label="ارائه‌دهنده">
            <Select placeholder="انتخاب ارائه‌دهنده" allowClear style={{ width: '100%' }}>
              <Select.Option value="hetzner">Hetzner</Select.Option>
              <Select.Option value="contabo">Contabo</Select.Option>
              <Select.Option value="digitalocean">DigitalOcean</Select.Option>
              <Select.Option value="vultr">Vultr</Select.Option>
              <Select.Option value="linode">Linode</Select.Option>
              <Select.Option value="aws">AWS</Select.Option>
              <Select.Option value="google">Google Cloud</Select.Option>
              <Select.Option value="azure">Azure</Select.Option>
              <Select.Option value="ovh">OVH</Select.Option>
              <Select.Option value="other">سایر</Select.Option>
            </Select>
          </Form.Item>

          <Form.Item name="agent_url" label="آدرس ایجنت">
            <Input placeholder="https://node.example.com:8443" />
          </Form.Item>

          <Form.Item name="enabled" valuePropName="checked">
            <Switch checkedChildren="فعال" unCheckedChildren="غیرفعال" />
          </Form.Item>
        </Form>
      </Modal>

      <Modal
        title="نصب از طریق SSH"
        open={sshModalVisible}
        onOk={() => sshForm.validateFields().then(onSshSubmit).catch(() => {})}
        onCancel={() => { setSshModalVisible(false); sshForm.resetFields(); }}
        width={520}
        destroyOnClose
      >
        <Form form={sshForm} layout="vertical" onFinish={onSshSubmit}>
          <Alert message="سرور مقصد باید SSH باز داشته باشد و دسترسی root یا sudo داشته باشد." type="info" style={{ marginBottom: 16 }} />

          <Form.Item name="host" label="IP سرور مقصد" rules={[{ required: true, message: 'IP سرور الزامی است' }]}>
            <Input placeholder="مثال: 185.100.200.50" />
          </Form.Item>

          <Form.Item name="port" label="پورت SSH" initialValue={22}>
            <InputNumber min={1} max={65535} style={{ width: '100%' }} />
          </Form.Item>

          <Form.Item name="user" label="کاربر SSH" initialValue="root" rules={[{ required: true }]}>
            <Input placeholder="root" />
          </Form.Item>

          <Form.Item name="password" label="رمز عبور">
            <Input.Password placeholder="رمز عبور SSH (اختیاری اگر کلید دارید)" />
          </Form.Item>

          <Form.Item name="key_path" label="مسیر کلید SSH">
            <Input placeholder="مثال: ~/.ssh/id_rsa" />
          </Form.Item>

          <Form.Item name="node_name" label="نام سرور در پنل" rules={[{ required: true }]}>
            <Input placeholder="مثال: frankfurt-1" />
          </Form.Item>
        </Form>
      </Modal>
    </div>
  );
};

export default Nodes;
