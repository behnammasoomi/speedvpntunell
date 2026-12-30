import React, { useState, useEffect } from 'react';
import { 
  Card, Table, Button, Modal, Form, Input, InputNumber, Select, 
  Space, Tag, Spin, Alert, Divider, Tabs, TabPane,
  Popconfirm, Tooltip, List, Avatar, Badge, Switch
} from 'antd';
import {
  PlusOutlined, EditOutlined, DeleteOutlined, ReloadOutlined,
  SettingOutlined, EyeOutlined, UserOutlined, DeleteOutlined,
  DownloadOutlined, KeyOutlined, CheckCircleOutlined, CloseCircleOutlined
} from '@ant-design/icons';
import { useTranslation } from 'react-i18next';
import { 
  useXUIInbounds, useXUI, useSyncWithXUI
} from '@hooks/useData';
import { type XUIInbound, type XUIClient, type XUIInboundSettings } from '@types';
import { formatBytes, formatDate } from '@utils/format';
import styles from './XUI.module.css';

const { Item } = Menu;

const XUI: React.FC = () => {
  const { t } = useTranslation();
  const [selectedInbound, setSelectedInbound] = useState<XUIInbound | null>(null);
  const [modalVisible, setModalVisible] = useState(false);
  const [clientModalVisible, setClientModalVisible] = useState(false);
  const [form] = Form.useForm();
  const [clientForm] = Form.useForm();
  const [searchText, setSearchText] = useState('');
  const [activeTab, setActiveTab] = useState<'inbounds' | 'clients'>('inbounds');
  
  const { inbounds, loading, refetch } = useXUIInbounds();
  const [createInbound] = useXUI().createInbound; // This would need to be properly implemented
  const [updateInbound] = useXUI().updateInbound;
  const [deleteInbound] = useXUI().deleteInbound;
  const [addClient] = useXUI().addClient;
  const [updateClient] = useXUI().updateClient;
  const [deleteClient] = useXUI().deleteClient;
  const [syncWithXUI] = useSyncWithXUI();

  const columns = [
    {
      title: 'نیت',
      dataIndex: 'remark',
      key: 'remark',
      width: 180,
    },
    {
      title: 'پورت',
      dataIndex: 'port',
      key: 'port',
      width: 80,
    },
    {
      title: 'پروتکل',
      dataIndex: 'protocol',
      key: 'protocol',
      width: 100,
      render: (val: string) => <Tag color="blue">{val.toUpperCase()}</Tag>,
    },
    {
      title: 'وضعیت',
      dataIndex: 'enable',
      key: 'status',
      width: 80,
      render: (val: boolean) => <Tag color={val ? 'success' : 'default'}>{val ? 'فعال' : 'غیرفعال'}</Tag>,
    },
    {
      title: 'کلاینت‌ها',
      dataIndex: 'settings',
      key: 'clients',
      width: 100,
      render: (val: string) => {
        try {
          const settings = JSON.parse(val);
          return settings.clients?.length || 0;
        } catch {
          return 0;
        }
      },
    },
    {
      title: 'اکشن‌ها',
      key: 'actions',
      width: 200,
      fixed: 'right',
      render: (_: any, record: any) => (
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

  const clientColumns = [
    { title: 'ایمیل', dataIndex: 'email', key: 'email', width: 200 },
    { title: 'UUID', dataIndex: 'id', key: 'id', width: 200, render: (v: string) => v.slice(0, 8) + '...' },
    { title: 'فعال', dataIndex: 'enable', key: 'enable', render: (v: boolean) => <Tag color={v ? 'success' : 'default'}>{v ? 'بله' : 'خیر'}</Tag> },
    { title: 'انقضا', dataIndex: 'expiryTime', key: 'expiry', render: (v: number) => v ? new Date(v).toLocaleDateString('fa-IR') : 'بدون انقضا' },
    { title: 'ترافیک کل', dataIndex: 'totalGB', key: 'traffic', render: (v: number) => v ? `${(v / 1e9).toFixed(2)} GB` : 'نامحدود' },
    { title: 'Flow', dataIndex: 'flow', key: 'flow', render: (v: string) => v || '-' },
    { title: 'SubID', dataIndex: 'subId', key: 'subId', render: (v: string) => v?.slice(0, 8) + '...' || '-' },
    { title: 'اکشن‌ها', key: 'actions', width: 150, render: (_: any, record: any) => (
      <Space size="small">
        <Button type="link" icon={<EditOutlined />} size="small" onClick={() => editClient(record)} />
        <Popconfirm title="حذف کلاینت" okText="حذف" okType="danger" cancelText="انصراف" onConfirm={() => handleDeleteClient(record)}>
          <Button type="link" danger icon={<DeleteOutlined />} size="small" />
        </Popconfirm>
      </Space>
    )},
  ];

  const handleSearch = (value: string) => setSearchText(value);
  const filteredInbounds = inbounds.filter(i => i.remark.toLowerCase().includes(searchText.toLowerCase()));

  const viewClients = (inbound: XUIInbound) => {
    setSelectedInbound(inbound);
    setActiveTab('clients');
  };

  const editInbound = (inbound: XUIInbound) => {
    // Would open edit modal
  };

  const handleDeleteInbound = async (id: number) => {
    try { await deleteInbound(id); refetch(); } catch (e) {}
  };

  const addClientModal = (inbound: XUIInbound) => {
    setSelectedInbound(inbound);
    clientForm.resetFields();
    clientForm.setFieldsValue({ inbound_id: inbound.id, enable: true, reset: 0 });
    setClientModalVisible(true);
  };

  const editClient = (client: XUIClient) => {
    clientForm.setFieldsValue(client);
    setClientModalVisible(true);
  };

  const handleDeleteClient = async (client: XUIClient) => {
    if (selectedInbound) {
      try { await deleteClient(selectedInbound.id, client.id); refetch(); } catch (e) {}
    }
  };

  const handleAddClient = async (values: any) => {
    if (selectedInbound) {
      try { await addClient(selectedInbound.id, values); setClientModalVisible(false); refetch(); } catch (e) {}
    }
  };

  const handleSync = async (inbound: XUIInbound) => {
    try { await syncWithXUI(inbound.id); refetch(); } catch (e) {}
  };

  return (
    <div className={styles.xuiPage}>
      <div className={styles.pageHeader}>
        <div>
          <h1>مدیریت ۳x-ui</h1>
          <p style={{ color: '#8c8c8c', margin: '4px 0 0' }}>مدیریت اینباندها و کلاینت‌های پنل ۳x-ui</p>
        </div>
        <Space>
          <Button icon={<ReloadOutlined />} onClick={refetch} loading={loading} />
          <Button icon={<PlusOutlined />} onClick={() => { /* add inbound modal */ }} type="primary">
            اینباند جدید
          </Button>
          <Button icon={<SyncOutlined />} onClick={() => handleSync(selectedInbound!)} disabled={!selectedInbound}>
            همگام‌سازی
          </Button>
        </Space>
      </div>

      <Tabs activeKey={activeTab} onChange={setActiveTab}>
        <TabPane tab={`اینباندها (${inbounds.length})`} key="inbounds">
          <div style={{ marginBottom: 16 }}>
            <Input.Search
              placeholder="جستجو اینباندها..."
              value={searchText}
              onChange={(e) => setSearchText(e.target.value)}
              style={{ width: 300 }}
              enterButton
            />
          </div>
          
          <Card bordered={false}>
            <Table
              columns={columns}
              dataSource={inbounds.filter(i => i.remark.toLowerCase().includes(searchText.toLowerCase()))}
              loading={loading}
              rowKey="id"
              pagination={{ pageSize: 20, showSizeChanger: true, showTotal: (total) => `مجموع ${total} اینباند` }}
              scroll={{ x: 1200 }}
            />
          </Card>
        </TabPane>

        <TabPane tab="کلاینت‌ها" key="clients">
          {selectedInbound ? (
            <div>
              <div style={{ marginBottom: 16 }}>
                <Space>
                  <h3 style={{ margin: 0 }}>{selectedInbound.remark}</h3>
                  <Tag color="blue">{selectedInbound.protocol.toUpperCase()}</Tag>
                  <Tag color={selectedInbound.enable ? 'success' : 'default'}>
                    {selectedInbound.enable ? 'فعال' : 'غیرفعال'}
                  </Tag>
                  <Space>
                    <Button icon={<PlusOutlined />} onClick={() => addClientModal(selectedInbound!)}>افزودن کلاینت</Button>
                    <Button icon={<SyncOutlined />} onClick={() => handleSync(selectedInbound!)}>همگام‌سازی</Button>
                  </Space>
                </Space>
              </div>
              <Card bordered={false}>
                <Table
                  columns={clientColumns}
                  dataSource={(() => {
                    try {
                      const settings = JSON.parse(selectedInbound?.settings || '{}');
                      return settings.clients || [];
                    } catch { return []; }
                  })()}
                  rowKey="id"
                  pagination={{ pageSize: 20, showSizeChanger: true }}
                />
              </Card>
            </div>
          ) : (
            <Alert message="هیچ اینباندی انتخاب نشده" type="info" description="از تب اینباندها یک اینباند را انتخاب کنید" />
          )}
        </TabPane>
      </Tabs>
    </div>
  );
};

export default XUI;