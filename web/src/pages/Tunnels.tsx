import React, { useState, useEffect } from 'react';
import { 
  Card, Table, Button, Modal, Form, Input, InputNumber, Select, 
  Space, Tag, Spin, Dropdown, Menu, Popconfirm, Tooltip,
  Tabs, Switch, Alert, Divider, Collapse, Descriptions, Steps, Spin
} from 'antd';
import {
  PlusOutlined, EditOutlined, DeleteOutlined, ReloadOutlined,
  SettingOutlined, EyeOutlined, PlayOutlined, StopOutlined,
  ReloadOutlined as ReloadIcon, CheckCircleOutlined, CloseCircleOutlined,
  ExclamationCircleOutlined, DownloadOutlined, ShareAltOutlined,
  LinkOutlined, SyncOutlined, DashboardOutlined
} from '@ant-design/icons';
import { useTranslation } from 'react-i18next';
import { 
  useTunnels, useCreateTunnel, useUpdateTunnel, useDeleteTunnel, 
  useStartTunnel, useStopTunnel, useRestartTunnel,
  useUpdateAutopilotConfig, useSwitchCarrier, useUpdateDownloadConfig,
  useSyncWithXUI, useTunnelEngines, useTunnelHealth, useSwitchHistory
} from '@hooks/useData';
import { type Tunnel, type TunnelEngineInfo, type AutopilotConfig, type DownloadConfig } from '@types';
import { formatBytes, formatDuration } from '@utils/format';
import styles from './Tunnels.module.css';

const { Item } = Menu;
const { TabPane } = Tabs;
const { Step } = Steps;

const Tunnels: React.FC = () => {
  const { t } = useTranslation();
  const [selectedTunnel, setSelectedTunnel] = useState<any>(null);
  const [modalVisible, setModalVisible] = useState(false);
  const [modalMode, setModalMode] = useState<'create' | 'edit'>('create');
  const [form] = Form.useForm();
  const [autopilotModalVisible, setAutopilotModalVisible] = useState(false);
  const [downloadModalVisible, setDownloadModalVisible] = useState(false);
  const [healthModalVisible, setHealthModalVisible] = useState(false);
  const [autopilotForm] = Form.useForm();
  const [downloadForm] = Form.useForm();
  const [searchText, setSearchText] = useState('');
  const [activeTab, setActiveTab] = useState<'list' | 'engines'>('list');
  const [wizardStep, setWizardStep] = useState(0);
  const [wizardData, setWizardData] = useState<any>({});
  
  const { tunnels, loading, refetch } = useTunnels(true);
  const { engines, loading: enginesLoading } = useTunnelEngines();
  
  const [createTunnel] = useCreateTunnel();
  const [updateTunnel] = useUpdateTunnel();
  const [deleteTunnel] = useDeleteTunnel();
  const [startTunnel] = useStartTunnel();
  const [stopTunnel] = useStopTunnel();
  const [restartTunnel] = useRestartTunnel();
  const [updateAutopilotConfig] = useUpdateAutopilotConfig();
  const [switchCarrier] = useSwitchCarrier();
  const [updateDownloadConfig] = useUpdateDownloadConfig();
  const [syncWithXUI] = useSyncWithXUI();

  const columns = [
    {
      title: 'نام',
      dataIndex: 'name',
      key: 'name',
      width: 180,
      render: (text: string, record: any) => (
        <Space>
          <span style={{ fontWeight: 500 }}>{text}</span>
          <Tag color={getEngineColor(record.engine)}>{getEngineLabel(record.engine)}</Tag>
        </Space>
      ),
    },
    {
      title: 'سرور',
      dataIndex: 'node_id',
      key: 'node',
      width: 120,
      render: (_: any, record: any) => record.node_id?.slice(0, 12) + '...',
    },
    {
      title: 'موتور',
      dataIndex: 'engine',
      key: 'engine',
      width: 110,
      render: (val: string) => (
        <Tag color={getEngineColor(val)}>{getEngineLabel(val)}</Tag>
      ),
    },
    {
      title: 'پورت',
      dataIndex: 'public_port',
      key: 'port',
      width: 80,
    },
    {
      title: 'مقصد',
      key: 'target',
      width: 160,
      render: (_: any, record: any) => `${record.target_host}:${record.target_port}`,
    },
    {
      title: 'وضعیت',
      dataIndex: 'status',
      key: 'status',
      width: 100,
      render: (val: string) => (
        <Tag color={getStatusColor(val)}>
          {getStatusText(val)}
        </Tag>
      ),
    },
    {
      title: 'تاخیر',
      dataIndex: 'latency_ms',
      key: 'latency',
      width: 100,
      render: (val: number) => val ? `${val.toFixed(0)} ms` : '-',
    },
    {
      title: 'اکشن‌ها',
      key: 'actions',
      width: 220,
      fixed: 'right',
      render: (_: any, record: any) => (
        <Space size="small">
          <Button type="link" icon={<EyeOutlined />} size="small" onClick={() => viewTunnel(record)} />
          <Button type="link" icon={<SettingOutlined />} size="small" onClick={() => editTunnel(record)} />
          <Dropdown overlay={({
            items: [
              { label: 'شروع', key: 'start', icon: <PlayOutlined />, onClick: () => handleStart(record) },
              { label: 'توقف', key: 'stop', icon: <StopOutlined />, onClick: () => handleStop(record) },
              { label: 'ری‌استارت', key: 'restart', icon: <ReloadIcon />, onClick: () => handleRestart(record) },
              { type: 'divider' },
              { label: 'اتوپایلوت', key: 'autopilot', icon: <SettingOutlined />, onClick: () => openAutopilotModal(record) },
              { label: 'دانلود مستقیم', key: 'download', icon: <DownloadOutlined />, onClick: () => openDownloadModal(record) },
              { label: 'سلامت تونل', key: 'health', icon: <DashboardOutlined />, onClick: () => openHealthModal(record) },
              { label: 'همگام‌سازی ۳x-ui', key: 'sync', icon: <SyncOutlined />, onClick: () => handleSync(record) },
              { type: 'divider' },
              { label: 'حذف', key: 'delete', icon: <DeleteOutlined />, danger: true, onClick: () => confirmDelete(record) },
            ]
          )}
            trigger={['click']}
          >
            <Button type="link" icon={<SettingOutlined />} size="small" />
          </Dropdown>
        </Space>
      ),
    },
  ];

  const handleSearch = (value: string) => {
    setSearchText(value);
  };

  const filteredTunnels = tunnels.filter(tunnel => 
    tunnel.name.toLowerCase().includes(searchText.toLowerCase()) ||
    tunnel.id.toLowerCase().includes(searchText.toLowerCase()) ||
    tunnel.target_host.toLowerCase().includes(searchText.toLowerCase())
  );

  const openCreateModal = () => {
    form.resetFields();
    setSelectedTunnel(null);
    setWizardStep(0);
    setWizardData({});
    setModalMode('create');
    setModalVisible(true);
  };

  const editTunnel = (tunnel: any) => {
    setSelectedTunnel(tunnel);
    form.setFieldsValue({
      name: tunnel.name,
      node_id: tunnel.node_id,
      engine: tunnel.engine,
      protocol: tunnel.protocol,
      public_port: tunnel.public_port,
      target_host: tunnel.target_host,
      target_port: tunnel.target_port,
      engine_config: JSON.stringify(tunnel.engine_config || {}, null, 2),
      auto_start: tunnel.auto_start,
      auto_restart: tunnel.auto_restart,
    });
    setModalMode('edit');
    setModalVisible(true);
  };

  const viewTunnel = (tunnel: any) => {
    // Navigate to detail page
  };

  const confirmDelete = (tunnel: any) => {
    Modal.confirm({
      title: 'حذف تونل',
      content: `آیا مطمئن هستید که می‌خواهید تونل "${tunnel.name}" حذف شود؟`,
      okText: 'حذف',
      okType: 'danger',
      cancelText: 'انصراف',
      onOk: async () => {
        try {
          await deleteTunnel(tunnel.id);
          refetch();
        } catch (e) {}
      },
    });
  };

  const handleStart = async (tunnel: any) => {
    try { await startTunnel(tunnel.id); refetch(); } catch (e) {}
  };
  const handleStop = async (tunnel: any) => {
    try { await stopTunnel(tunnel.id); refetch(); } catch (e) {}
  };
  const handleRestart = async (tunnel: any) => {
    try { await restartTunnel(tunnel.id); refetch(); } catch (e) {}
  };
  const handleSync = async (tunnel: any) => {
    try { await syncWithXUI(tunnel.id); refetch(); } catch (e) {}
  };

  const onSubmit = async (values: any) => {
    try {
      const engineConfig = values.engine_config ? JSON.parse(values.engine_config) : {};
      const data = {
        ...values,
        engine_config,
        public_port: Number(values.public_port),
        target_port: values.target_port ? Number(values.target_port) : undefined,
        auto_start: values.auto_start,
        auto_restart: values.auto_restart,
      };

      if (modalMode === 'create') {
        await createTunnel(data);
      } else if (selectedTunnel) {
        await updateTunnel({ id: selectedTunnel.id, data });
      }
      setModalVisible(false);
      form.resetFields();
      refetch();
    } catch (e) {
      // Error handled in hook
    }
  };

  // Wizard steps for tunnel creation
  const wizardSteps = [
    { title: 'موتور', description: 'انتخاب موتور تونل' },
    { title: 'پیکربندی', description: 'تنظیمات پایه تونل' },
    { title: 'پیشرفته', description: 'تنظیمات پیشرفته و اتوپایلوت' },
    { title: 'تایید', description: 'مرور و ایجاد تونل' },
  ];

  const nextStep = () => setWizardStep(s => Math.min(s + 1, 3));
  const prevStep = () => setWizardStep(s => Math.max(s - 1, 0));

  const handleWizardNext = () => {
    form.validateFields().then(values => {
      setWizardData({ ...wizardData, ...values });
      nextStep();
    }).catch(() => {});
  };

  const handleWizardSubmit = async (values: any) => {
    const allData = { ...wizardData, ...values };
    try {
      const engineConfig = allData.engine_config ? JSON.parse(allData.engine_config) : {};
      const data = {
        ...allData,
        engine_config,
        public_port: Number(allData.public_port),
        target_port: allData.target_port ? Number(allData.target_port) : undefined,
        auto_start: allData.auto_start,
        auto_restart: allData.auto_restart,
      };
      await createTunnel(data);
      setModalVisible(false);
      form.resetFields();
      setWizardStep(0);
      setWizardData({});
      refetch();
    } catch (e) {}
  };

  return (
    <div className={styles.tunnelsPage}>
      <div className={styles.pageHeader}>
        <div>
          <h1>تونل‌ها</h1>
          <p style={{ color: '#8c8c8c', margin: '4px 0 0' }}>ساخت، مدیریت و نظارت بر تونل‌های ارتباطی</p>
        </div>
        <Space>
          <Button icon={<ReloadOutlined />} onClick={refetch} loading={loading} />
          <Button icon={<PlusOutlined />} onClick={openCreateModal} type="primary">
            تونل جدید
          </Button>
        </Space>
      </div>

      <Tabs defaultActiveKey="list" onChange={setActiveTab} className={styles.tabs}>
        <TabPane tab="لیست تونل‌ها" key="list">
          <div style={{ marginBottom: 16 }}>
            <Space>
              <Input.Search
                placeholder="جستجو تونل‌ها..."
                value={searchText}
                onChange={(e) => setSearchText(e.target.value)}
                style={{ width: 300 }}
                enterButton
              />
              <span style={{ color: '#8c8c8c', marginLeft: 8 }}>
                مجموع {tunnels.length} تونل
              </span>
            </Space>
          </div>
          
          <Card bordered={false}>
            <Table
              columns={columns}
              dataSource={tunnels}
              loading={loading}
              rowKey="id"
              pagination={{ pageSize: 20, showSizeChanger: true, showTotal: (total) => `مجموع ${total} تونل` }}
              scroll={{ x: 1400 }}
            />
          </Card>
        </TabPane>

        <TabPane tab="موتورهای تونل" key="engines">
          <Card>
            {enginesLoading ? <Spin /> : (
              <div className={styles.engineGrid}>
                {engines.map(engine => (
                  <Card key={engine.name} className={styles.engineCard} hoverable>
                    <div className={styles.engineHeader}>
                      <h4>{engine.label}</h4>
                      <Tag color={engine.ready ? 'success' : 'error'}>
                        {engine.ready ? 'آماده' : 'نامشخص'}
                      </Tag>
                    </div>
                    <p className={styles.engineDesc}>{engine.description}</p>
                    <div className={styles.engineMeta}>
                      <span className={styles.metaItem}>
                        <strong>باینری:</strong> {engine.binary || 'پیش‌فرض'}
                      </span>
                      <span className={styles.metaItem}>
                        <strong>پروتکل‌ها:</strong> {engine.protocols.join(', ')}
                      </span>
                      {engine.requires_gre && <span className={styles.metaItem}>نیاز به GRE</span>}
                    </div>
                    {engine.ready_note && (
                      <Alert message={engine.ready_note} type="info" style={{ marginTop: 12 }} />
                    )}
                  </Card>
                ))}
              </div>
            )}
          </Card>
        </TabPane>
      </Tabs>

      {/* Create/Edit Modal - Wizard */}
      <Modal
        title={modalMode === 'create' ? 'ساخت تونل جدید' : 'ویرایش تونل'}
        open={modalVisible}
        onOk={wizardStep === 3 ? () => form.validateFields().then(handleWizardSubmit).catch(() => {}) : nextStep}
        onCancel={() => { setModalVisible(false); form.resetFields(); setWizardStep(0); }}
        confirmLoading={false}
        width={680}
        destroyOnClose
        footer={[
          wizardStep > 0 && <Button onClick={prevStep}>قبلی</Button>,
          wizardStep < 3 ? <Button type="primary" onClick={nextStep}>مرحله بعد</Button> : (
            <Button type="primary" htmlType="submit" form="tunnel-form">
              {modalMode === 'create' ? 'ایجاد تونل' : 'ذخیره تغییرات'}
            </Button>
          ),
        ]}
      >
        <Form form={form} layout="vertical" id="tunnel-form">
          <Steps current={wizardStep} direction="vertical" className={styles.wizardSteps}>
            {wizardSteps.map((step, i) => <Step key={i} title={step.title} description={step.description} />)}
          </Steps>
          
          {wizardStep === 0 && (
            <Form form={form} layout="vertical">
              <Alert message="انتخاب موتور تونل مناسب" type="info" description="هر موتور ویژگی‌های منحصر به فردی دارد. برای ایران معمولاً GRE+FRP یا Xray توصیه می‌شود." type="info" style={{ marginBottom: 16 }} />
              
              <Form.Item name="engine" label="موتور تونل" rules={[{ required: true }]}>
                <Select placeholder="انتخاب موتور" style={{ width: '100%' }}>
                  {engines.map(e => <Select.Option key={e.name} value={e.name} disabled={!e.ready}>
                    {e.label} ({e.name}) {e.requires_gre && '(نیاز به GRE)'}
                  </Select.Option>)}
                </Select>
              </Form.Item>
              
              <Form.Item name="protocol" label="پروتکل" initialValue="tcp" rules={[{ required: true }]}>
                <Select style={{ width: '100%' }}>
                  <Select.Option value="tcp">TCP</Select.Option>
                  <Select.Option value="udp">UDP</Select.Option>
                </Select>
              </Form.Item>
            </Form>
          )}
          
          {wizardStep === 1 && (
            <Form form={form} layout="vertical">
              <Form.Item name="name" label="نام تونل" rules={[{ required: true, message: 'نام تونل الزامی است' }]}>
                <Input placeholder="مثال: frankfurt-to-iran" />
              </Form.Item>
              
              <Form.Item name="node_id" label="سرور مقصد" rules={[{ required: true }]}>
                <Select placeholder="انتخاب سرور" style={{ width: '100%' }}>
                  {/* Would populate from nodes list */}
                </Select>
              </Form.Item>
              
              <Form.Item name="public_port" label="پورت عمومی (روی سرور ایران)" rules={[{ required: true }]}>
                <InputNumber min={1} max={65535} style={{ width: '100%' }} />
              </Form.Item>
              
              <Form.Item name="target_host" label="آدرس مقصد" initialValue="127.0.0.1">
                <Input placeholder="127.0.0.1" />
              </Form.Item>
              
              <Form.Item name="target_port" label="پورت مقصد" rules={[{ required: true }]}>
                <InputNumber min={1} max={65535} style={{ width: '100%' }} />
              </Form.Item>
              
              <Form.Item name="protocol" label="پروتکل" initialValue="tcp" rules={[{ required: true }]}>
                <Select style={{ width: '100%' }}>
                  <Select.Option value="tcp">TCP</Select.Option>
                  <Select.Option value="udp">UDP</Select.Option>
                </Select>
              </Form.Item>
            </Form>
          )}
          
          {wizardStep === 2 && (
            <Form form={form} layout="vertical">
              <Form.Item name="auto_start" valuePropName="checked">
                <Switch checkedChildren="خودکار شروع شود" unCheckedChildren="دستی" defaultChecked />
              </Form.Item>
              
              <Form.Item name="auto_restart" valuePropName="checked">
                <Switch checkedChildren="خودکار ری‌استارت در صورت خطا" unCheckedChildren="خیر" defaultChecked />
              </Form.Item>
              
              <Form.Item name="engine_config" label="تنظیمات موتور (JSON)">
                <TextArea rows={8} placeholder='{"gre_cover": "wss", "frp_transport": "tcp"}' />
              </Form.Item>
            </Form>
          )}
          
          {wizardStep === 3 && (
            <Descriptions column={1} title="مرور نهایی" className={styles.reviewDesc}>
              <Descriptions.Item label="نام تونل">{wizardData.name}</Descriptions.Item>
              <Descriptions.Item label="موتور">{wizardData.engine}</Descriptions.Item>
              <Descriptions.Item label="پروتکل">{wizardData.protocol}</Descriptions.Item>
              <Descriptions.Item label="پورت عمومی">{wizardData.public_port}</Descriptions.Item>
              <Descriptions.Item label="مقصد">{wizardData.target_host}:{wizardData.target_port}</Descriptions.Item>
              <Descriptions.Item label="موتور تونل">{wizardData.engine}</Descriptions.Item>
              <Descriptions.Item label="شروع خودکار">{wizardData.auto_start ? 'بله' : 'خیر'}</Descriptions.Item>
            </Descriptions>
          )}
        </Form>
      </Modal>

      {/* Autopilot Modal */}
      <Modal
        title="تنظیمات اتوپایلوت"
        open={autopilotModalVisible}
        onOk={() => autopilotForm.validateFields().then(values => {
          if (selectedTunnel) {
            updateAutopilotConfig({ id: selectedTunnel.id, data: values });
            setAutopilotModalVisible(false);
          }
        }).catch(() => {})}
        onCancel={() => setAutopilotModalVisible(false)}
        confirmLoading={false}
        width={520}
        destroyOnClose
      >
        <Form form={autopilotForm} layout="vertical">
          <Form.Item name="enabled" valuePropName="checked">
            <Switch checkedChildren="فعال" unCheckedChildren="غیرفعال" />
          </Form.Item>
          
          <Form.Item name="check_interval_sec" label="فاصله چک (ثانیه)" initialValue={60}>
            <InputNumber min={10} max={3600} style={{ width: '100%' }} />
          </Form.Item>
          
          <Form.Item name="failure_threshold" label="آستانه خطا" initialValue={3}>
            <InputNumber min={1} max={10} style={{ width: '100%' }} />
          </Form.Item>
          
          <Form.Item name="max_latency_ms" label="حداکثر تاخیر (میلی‌ثانیه)" initialValue={500}>
            <InputNumber min={50} max={5000} style={{ width: '100%' }} />
          </Form.Item>
          
          <Form.Item name="max_loss_pct" label="حداکثر ضایعات (%)" initialValue={10}>
            <InputNumber min={1} max={100} style={{ width: '100%' }} />
          </Form.Item>
          
          <Form.Item name="cooldown_sec" label="کولداون (ثانیه)" initialValue={300}>
            <InputNumber min={60} max={3600} style={{ width: '100%' }} />
          </Form.Item>
          
          <Form.Item name="notify_on_switch" valuePropName="checked">
            <Switch checkedChildren="اعلام تغییر حامل" unCheckedChildren="خیر" />
          </Form.Item>
        </Form>
      </Modal>

      {/* Download Config Modal */}
      <Modal
        title="تنظیمات دانلود مستقیم (XHTTP)"
        open={downloadModalVisible}
        onOk={() => downloadForm.validateFields().then(values => {
          if (selectedTunnel) {
            updateDownloadConfig({ id: selectedTunnel.id, data: values });
            setDownloadModalVisible(false);
          }
        }).catch(() => {})}
        onCancel={() => setDownloadModalVisible(false)}
        confirmLoading={false}
        width={520}
        destroyOnClose
      >
        <Form form={downloadForm} layout="vertical">
          <Form.Item name="enabled" valuePropName="checked">
            <Switch checkedChildren="فعال" unCheckedChildren="غیرفعال" />
          </Form.Item>
          
          <Form.Item name="address" label="آدرس سرور دانلود">
            <Input placeholder="example.com:16953" />
          </Form.Item>
          
          <Form.Item name="network" label="شبکه" initialValue="xhttp">
            <Select style={{ width: '100%' }}>
              <Select.Option value="xhttp">XHTTP</Select.Option>
              <Select.Option value="tcp">TCP</Select.Option>
            </Select>
          </Form.Item>
          
          <Form.Item name="security" label="امنیت" initialValue="reality">
            <Select style={{ width: '100%' }}>
              <Select.Option value="reality">REALITY</Select.Option>
              <Select.Option value="tls">TLS</Select.Option>
              <Select.Option value="none">بدون</Select.Option>
            </Select>
          </Form.Item>
          
          <Form.Item name="sni" label="SNI">
            <Input placeholder="www.example.com" />
          </Form.Item>
          
          <Form.Item name="fp" label="Fingerprint" initialValue="chrome">
            <Input placeholder="chrome" />
          </Form.Item>
          
          <Form.Item name="public_key" label="کلید عمومی">
            <Input placeholder="کلید عمومی REALITY" />
          </Form.Item>
          
          <Form.Item name="short_id" label="Short ID">
            <Input placeholder="short-id" />
          </Form.Item>
          
          <Form.Item name="spider_x" label="SpiderX" initialValue="/">
            <Input placeholder="/" />
          </Form.Item>
        </Form>
      </Modal>

      {/* Health Modal */}
      <Modal
        title="سلامت تونل"
        open={healthModalVisible}
        onCancel={() => setHealthModalVisible(false)}
        width={800}
        destroyOnClose
      >
        {selectedTunnel && (
          <div>
            {/* Would show tunnel health details */}
          </div>
        )}
      </Modal>
    </div>
  );
};

// Helper functions
function getStatusColor(status: string): string {
  switch (status) {
    case 'running': return 'success';
    case 'degraded': return 'warning';
    case 'error': return 'error';
    default: return 'default';
  }
}

function getStatusText(status: string): string {
  switch (status) {
    case 'running': return 'اجرا';
    case 'stopped': return 'متوقف';
    case 'degraded': return 'دیگریده';
    case 'error': return 'خطا';
    default: return status;
  }
}

function getEngineLabel(engine: string): string {
  const labels: Record<string, string> = {
    'gre-frp': 'GRE+FRP',
    'gre-link': 'GRE Link',
    'backhaul': 'Backhaul',
    'xray': 'Xray',
    'baqer': 'باقر',
    'spoof': 'اسپوف',
    'raket': 'راکت',
    'sarab': 'سراب',
  };
  return labels[engine] || engine;
}

function getEngineColor(engine: string): string {
  const colors: Record<string, string> = {
    'gre-frp': 'blue',
    'gre-link': 'green',
    'backhaul': 'gold',
    'xray': 'purple',
    'baqer': 'red',
    'spoof': 'default',
    'raket': 'lime',
    'sarab': 'cyan',
  };
  return colors[engine] || 'default';
}

function getStatusColor(status: string): string {
  switch (status) {
    case 'running': return 'success';
    case 'degraded': return 'warning';
    case 'error': return 'error';
    default: return 'default';
  }
}

function getStatusText(status: string): string {
  switch (status) {
    case 'running': return 'اجرا';
    case 'stopped': return 'متوقف';
    case 'degraded': return 'دیگریده';
    case 'error': return 'خطا';
    default: return status;
  }
}

export default Tunnels;