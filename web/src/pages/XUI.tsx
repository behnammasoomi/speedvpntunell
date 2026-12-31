import React, { useState } from 'react';
import {
  Card, Table, Button, Modal, Form, Input, InputNumber, Select,
  Space, Tag, Alert, Tabs, Popconfirm, Switch, Descriptions,
} from 'antd';
import type { ColumnsType } from 'antd/es/table';
import {
  PlusOutlined, EditOutlined, DeleteOutlined, ReloadOutlined,
  SettingOutlined, EyeOutlined,
} from '@ant-design/icons';
import { useXUIInbounds, useXUI } from '@hooks/useData';
import type { XUIInbound, XUIClient } from '@types';
import styles from './XUI.module.css';

const parseClients = (raw?: string): XUIClient[] => {
  try {
    const parsed = JSON.parse(raw || '{}');
    return Array.isArray(parsed.clients) ? parsed.clients : [];
  } catch {
    return [];
  }
};

const XUI: React.FC = () => {
  const [selectedInbound, setSelectedInbound] = useState<XUIInbound | null>(null);
  const [inboundModalVisible, setInboundModalVisible] = useState(false);
  const [inboundModalMode, setInboundModalMode] = useState<'create' | 'edit'>('create');
  const [clientModalVisible, setClientModalVisible] = useState(false);
  const [editingClient, setEditingClient] = useState<XUIClient | null>(null);
  const [inboundForm] = Form.useForm();
  const [clientForm] = Form.useForm();
  const [searchText, setSearchText] = useState('');
  const [activeTab, setActiveTab] = useState<'inbounds' | 'clients'>('inbounds');

  const { inbounds, loading, refetch } = useXUIInbounds();
  const {
    createInbound, updateInbound, deleteInbound,
    addClient, updateClient, deleteClient,
  } = useXUI();

  const filteredInbounds = inbounds.filter(i =>
    (i.remark || '').toLowerCase().includes(searchText.toLowerCase()) ||
    (i.tag || '').toLowerCase().includes(searchText.toLowerCase())
  );

  const clients = selectedInbound ? parseClients(selectedInbound.settings) : [];
  const currentClients = selectedInbound
    ? parseClients(inbounds.find(i => i.id === selectedInbound.id)?.settings || selectedInbound.settings)
    : [];

  const openCreateInbound = () => {
    inboundForm.resetFields();
    inboundForm.setFieldsValue({
      protocol: 'vless',
      listen: '',
      port: 443,
      enable: true,
      settings: JSON.stringify({ clients: [], decryption: 'none', fallbacks: [] }, null, 2),
      streamSettings: JSON.stringify({ network: 'xhttp', security: 'reality', xhttpSettings: { path: '/', mode: 'auto' }, realitySettings: { show: false, dest: '', serverNames: [], privateKey: '', shortIds: [''] } }, null, 2),
      sniffing: JSON.stringify({ enabled: true, destOverride: ['http', 'tls', 'quic'] }),
    });
    setInboundModalMode('create');
    setSelectedInbound(null);
    setInboundModalVisible(true);
  };

  const editInbound = (inbound: XUIInbound) => {
    setSelectedInbound(inbound);
    inboundForm.setFieldsValue({
      remark: inbound.remark,
      port: inbound.port,
      protocol: inbound.protocol,
      tag: inbound.tag,
      listen: inbound.listen,
      enable: inbound.enable,
      settings: inbound.settings,
      streamSettings: inbound.streamSettings,
      sniffing: inbound.sniffing,
    });
    setInboundModalMode('edit');
    setInboundModalVisible(true);
  };

  const viewClients = (inbound: XUIInbound) => {
    setSelectedInbound(inbound);
    setActiveTab('clients');
  };

  const handleInboundSubmit = async () => {
    try {
      const values = await inboundForm.validateFields();
      const data = {
        remark: values.remark,
        port: Number(values.port),
        protocol: values.protocol,
        tag: values.tag || `${values.protocol}-${values.port}`,
        listen: values.listen || '',
        enable: values.enable !== false,
        settings: values.settings,
        streamSettings: values.streamSettings,
        sniffing: values.sniffing,
      };
      if (inboundModalMode === 'create') {
        await createInbound(data);
      } else if (selectedInbound) {
        await updateInbound({ id: selectedInbound.id, data });
      }
      setInboundModalVisible(false);
      refetch();
    } catch {
      // handled
    }
  };

  const handleDeleteInbound = async (id: number) => {
    try {
      await deleteInbound(id);
      if (selectedInbound?.id === id) setSelectedInbound(null);
      refetch();
    } catch {
      // handled
    }
  };

  const addClientModal = (inbound: XUIInbound) => {
    setSelectedInbound(inbound);
    setEditingClient(null);
    clientForm.resetFields();
    clientForm.setFieldsValue({ enable: true, totalGB: 0, expiryTime: 0, flow: '' });
    setClientModalVisible(true);
  };

  const editClientModal = (inbound: XUIInbound, client: XUIClient) => {
    setSelectedInbound(inbound);
    setEditingClient(client);
    clientForm.setFieldsValue({
      email: client.email,
      id: client.id,
      enable: client.enable,
      totalGB: client.totalGB || 0,
      expiryTime: client.expiryTime || 0,
      flow: client.flow || '',
      subId: client.subId || '',
    });
    setClientModalVisible(true);
  };

  const handleClientSubmit = async () => {
    try {
      const values = await clientForm.validateFields();
      if (!selectedInbound) return;
      const data = {
        email: values.email,
        id: values.id || undefined,
        enable: values.enable !== false,
        totalGB: Number(values.totalGB ?? 0),
        expiryTime: Number(values.expiryTime ?? 0),
        flow: values.flow || '',
        subId: values.subId || '',
      };
      if (editingClient) {
        await updateClient({ inboundId: selectedInbound.id, clientId: editingClient.id, data });
      } else {
        await addClient({ inboundId: selectedInbound.id, data });
      }
      setClientModalVisible(false);
      clientForm.resetFields();
      refetch();
    } catch {
      // handled
    }
  };

  const handleDeleteClient = async (client: XUIClient) => {
    if (!selectedInbound) return;
    try {
      await deleteClient({ inboundId: selectedInbound.id, clientId: client.id });
      refetch();
    } catch {
      // handled
    }
  };

  const viewInbound = (inbound: XUIInbound) => {
    Modal.info({
      title: `اطلاعات اینباند: ${inbound.remark}`,
      width: 680,
      content: (
        <Descriptions column={1} size="small" style={{ marginTop: 12 }}>
          <Descriptions.Item label="شناسه">{inbound.id}</Descriptions.Item>
          <Descriptions.Item label="پورت">{inbound.port}</Descriptions.Item>
          <Descriptions.Item label="پروتکل">{inbound.protocol}</Descriptions.Item>
          <Descriptions.Item label="تگ">{inbound.tag}</Descriptions.Item>
          <Descriptions.Item label="وضعیت">
            <Tag color={inbound.enable ? 'success' : 'default'}>{inbound.enable ? 'فعال' : 'غیرفعال'}</Tag>
          </Descriptions.Item>
          <Descriptions.Item label="تعداد کلاینت">{parseClients(inbound.settings).length}</Descriptions.Item>
        </Descriptions>
      ),
    });
  };

  const columns: ColumnsType<XUIInbound> = [
    {
      title: 'نام',
      dataIndex: 'remark',
      key: 'remark',
      width: 180,
      render: (text: string, record: XUIInbound) => (
        <Button type="link" style={{ padding: 0 }} onClick={() => viewInbound(record)}>
          {text || '-'}
        </Button>
      ),
    },
    { title: 'پورت', dataIndex: 'port', key: 'port', width: 80 },
    {
      title: 'پروتکل',
      dataIndex: 'protocol',
      key: 'protocol',
      width: 110,
      render: (val: string) => <Tag color="blue">{(val || '').toUpperCase()}</Tag>,
    },
    {
      title: 'وضعیت',
      dataIndex: 'enable',
      key: 'status',
      width: 100,
      render: (val: boolean) => <Tag color={val ? 'success' : 'default'}>{val ? 'فعال' : 'غیرفعال'}</Tag>,
    },
    {
      title: 'کلاینت‌ها',
      key: 'clients',
      width: 100,
      render: (_: unknown, record: XUIInbound) => parseClients(record.settings).length,
    },
    {
      title: 'اکشن‌ها',
      key: 'actions',
      width: 200,
      fixed: 'right',
      render: (_: unknown, record: XUIInbound) => (
        <Space size="small">
          <Button type="link" icon={<EyeOutlined />} size="small" onClick={() => viewClients(record)} />
          <Button type="link" icon={<PlusOutlined />} size="small" onClick={() => addClientModal(record)} />
          <Button type="link" icon={<SettingOutlined />} size="small" onClick={() => editInbound(record)} />
          <Popconfirm
            title="حذف اینباند"
            description="آیا مطمئن هستید؟"
            okText="حذف"
            okType="danger"
            cancelText="انصراف"
            onConfirm={() => handleDeleteInbound(record.id)}
          >
            <Button type="link" danger icon={<DeleteOutlined />} size="small" />
          </Popconfirm>
        </Space>
      ),
    },
  ];

  const clientColumns: ColumnsType<XUIClient> = [
    { title: 'ایمیل', dataIndex: 'email', key: 'email', width: 200 },
    {
      title: 'UUID',
      dataIndex: 'id',
      key: 'id',
      width: 160,
      render: (v: string) => (v ? `${v.slice(0, 8)}...` : '-'),
    },
    {
      title: 'فعال',
      dataIndex: 'enable',
      key: 'enable',
      width: 90,
      render: (v: boolean) => <Tag color={v ? 'success' : 'default'}>{v ? 'بله' : 'خیر'}</Tag>,
    },
    {
      title: 'انقضا',
      dataIndex: 'expiryTime',
      key: 'expiry',
      width: 130,
      render: (v: number) => (v ? new Date(v).toLocaleDateString('fa-IR') : 'بدون انقضا'),
    },
    {
      title: 'ترافیک کل',
      dataIndex: 'totalGB',
      key: 'traffic',
      width: 120,
      render: (v: number) => (v ? `${(v / 1e9).toFixed(2)} GB` : 'نامحدود'),
    },
    { title: 'Flow', dataIndex: 'flow', key: 'flow', width: 110, render: (v: string) => v || '-' },
    {
      title: 'SubID',
      dataIndex: 'subId',
      key: 'subId',
      width: 120,
      render: (v: string) => (v ? `${v.slice(0, 8)}...` : '-'),
    },
    {
      title: 'اکشن‌ها',
      key: 'actions',
      width: 130,
      render: (_: unknown, record: XUIClient) => (
        <Space size="small">
          <Button type="link" icon={<EditOutlined />} size="small" onClick={() => selectedInbound && editClientModal(selectedInbound, record)} />
          <Popconfirm title="حذف کلاینت" okText="حذف" okType="danger" cancelText="انصراف" onConfirm={() => handleDeleteClient(record)}>
            <Button type="link" danger icon={<DeleteOutlined />} size="small" />
          </Popconfirm>
        </Space>
      ),
    },
  ];

  return (
    <div className={styles.xuiPage}>
      <div className={styles.pageHeader}>
        <div>
          <h1>مدیریت ۳x-ui</h1>
          <p style={{ color: '#8c8c8c', margin: '4px 0 0' }}>مدیریت اینباندها و کلاینت‌های پنل ۳x-ui</p>
        </div>
        <Space>
          <Button icon={<ReloadOutlined />} onClick={refetch} loading={loading} />
          <Button icon={<PlusOutlined />} onClick={openCreateInbound} type="primary">
            اینباند جدید
          </Button>
        </Space>
      </div>

      <Tabs
        activeKey={activeTab}
        onChange={key => setActiveTab(key as 'inbounds' | 'clients')}
        items={[
          {
            key: 'inbounds',
            label: `اینباندها (${inbounds.length})`,
            children: (
              <>
                <div style={{ marginBottom: 16 }}>
                  <Input.Search
                    placeholder="جستجو اینباندها..."
                    value={searchText}
                    onChange={e => setSearchText(e.target.value)}
                    style={{ width: 300 }}
                    enterButton
                  />
                </div>
                <Card bordered={false}>
                  <Table
                    columns={columns}
                    dataSource={filteredInbounds}
                    loading={loading}
                    rowKey="id"
                    pagination={{ pageSize: 20, showSizeChanger: true, showTotal: total => `مجموع ${total} اینباند` }}
                    scroll={{ x: 1000 }}
                  />
                </Card>
              </>
            ),
          },
          {
            key: 'clients',
            label: 'کلاینت‌ها',
            children: selectedInbound ? (
              <div>
                <div style={{ marginBottom: 16 }}>
                  <Space wrap>
                    <h3 style={{ margin: 0 }}>{selectedInbound.remark}</h3>
                    <Tag color="blue">{(selectedInbound.protocol || '').toUpperCase()}</Tag>
                    <Tag color={selectedInbound.enable ? 'success' : 'default'}>
                      {selectedInbound.enable ? 'فعال' : 'غیرفعال'}
                    </Tag>
                    <Button icon={<PlusOutlined />} onClick={() => addClientModal(selectedInbound)}>افزودن کلاینت</Button>
                    <Button icon={<ReloadOutlined />} onClick={refetch} loading={loading}>بروزرسانی</Button>
                  </Space>
                </div>
                <Card bordered={false}>
                  <Table
                    columns={clientColumns}
                    dataSource={clients.length ? clients : currentClients}
                    rowKey="id"
                    loading={loading}
                    pagination={{ pageSize: 20, showSizeChanger: true }}
                    scroll={{ x: 900 }}
                  />
                </Card>
              </div>
            ) : (
              <Alert message="هیچ اینباندی انتخاب نشده" type="info" description="از تب اینباندها روی آیکن چشم یک اینباند را انتخاب کنید" />
            ),
          },
        ]}
      />

      <Modal
        title={inboundModalMode === 'create' ? 'اینباند جدید' : 'ویرایش اینباند'}
        open={inboundModalVisible}
        onOk={handleInboundSubmit}
        onCancel={() => { setInboundModalVisible(false); inboundForm.resetFields(); }}
        width={680}
        destroyOnClose
      >
        <Form form={inboundForm} layout="vertical">
          <Space style={{ width: '100%' }} size="middle">
            <Form.Item name="remark" label="نام (Remark)" rules={[{ required: true }]} style={{ width: 240 }}>
              <Input placeholder="Iran-XHTTP" />
            </Form.Item>
            <Form.Item name="protocol" label="پروتکل" rules={[{ required: true }]} style={{ width: 160 }}>
              <Select>
                <Select.Option value="vless">VLESS</Select.Option>
                <Select.Option value="vmess">VMess</Select.Option>
                <Select.Option value="trojan">Trojan</Select.Option>
                <Select.Option value="shadowsocks">Shadowsocks</Select.Option>
              </Select>
            </Form.Item>
            <Form.Item name="port" label="پورت" rules={[{ required: true }]} style={{ width: 120 }}>
              <InputNumber min={1} max={65535} style={{ width: '100%' }} />
            </Form.Item>
          </Space>
          <Form.Item name="tag" label="تگ (اختیاری)">
            <Input placeholder="inbound-443" />
          </Form.Item>
          <Form.Item name="listen" label="Listen (اختیاری)">
            <Input placeholder="" />
          </Form.Item>
          <Form.Item name="enable" label="فعال" valuePropName="checked">
            <Switch checkedChildren="فعال" unCheckedChildren="غیرفعال" />
          </Form.Item>
          <Form.Item name="settings" label="Settings (JSON)" rules={[{ required: true }]}>
            <Input.TextArea rows={6} />
          </Form.Item>
          <Form.Item name="streamSettings" label="Stream Settings (JSON)" rules={[{ required: true }]}>
            <Input.TextArea rows={6} />
          </Form.Item>
          <Form.Item name="sniffing" label="Sniffing (JSON)">
            <Input.TextArea rows={3} />
          </Form.Item>
        </Form>
      </Modal>

      <Modal
        title={editingClient ? 'ویرایش کلاینت' : 'افزودن کلاینت'}
        open={clientModalVisible}
        onOk={handleClientSubmit}
        onCancel={() => { setClientModalVisible(false); clientForm.resetFields(); setEditingClient(null); }}
        width={520}
        destroyOnClose
      >
        <Form form={clientForm} layout="vertical">
          <Form.Item name="email" label="ایمیل / نام کلاینت" rules={[{ required: true }]}>
            <Input placeholder="client@example.com" />
          </Form.Item>
          {!editingClient && (
            <Form.Item name="id" label="UUID (اختیاری)">
              <Input placeholder="خودکار تولید می‌شود" />
            </Form.Item>
          )}
          <Form.Item name="enable" label="فعال" valuePropName="checked">
            <Switch checkedChildren="فعال" unCheckedChildren="غیرفعال" />
          </Form.Item>
          <Form.Item name="totalGB" label="سقف ترافیک (بایت، 0=نامحدود)">
            <InputNumber min={0} style={{ width: '100%' }} />
          </Form.Item>
          <Form.Item name="expiryTime" label="زمان انقضا (میلی‌ثانیه epoch، 0=بدون انقضا)">
            <InputNumber min={0} style={{ width: '100%' }} />
          </Form.Item>
          <Form.Item name="flow" label="Flow">
            <Input placeholder="" />
          </Form.Item>
          <Form.Item name="subId" label="SubID">
            <Input placeholder="" />
          </Form.Item>
        </Form>
      </Modal>
    </div>
  );
};

export default XUI;
