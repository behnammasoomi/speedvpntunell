import React, { useState } from 'react';
import {
  Card, Table, Button, Modal, Form, Input, InputNumber, Select,
  Space, Tag, Dropdown, Switch, Alert, Descriptions, Steps,
  Tabs, Spin, Descriptions as AntDescriptions,
} from 'antd';
import type { ColumnsType } from 'antd/es/table';
import type { MenuProps } from 'antd';
import {
  PlusOutlined, DeleteOutlined, ReloadOutlined,
  SettingOutlined, EyeOutlined, CaretRightOutlined, StopOutlined,
  DownloadOutlined, SyncOutlined, DashboardOutlined,
} from '@ant-design/icons';
import {
  useTunnels, useCreateTunnel, useUpdateTunnel, useDeleteTunnel,
  useStartTunnel, useStopTunnel, useRestartTunnel,
  useUpdateAutopilotConfig, useUpdateDownloadConfig,
  useSyncWithXUI, useTunnelEngines, useTunnelHealth, useNodes,
} from '@hooks/useData';
import type { Tunnel, TunnelEngineInfo, AutopilotConfig, DownloadConfig } from '@types';
import styles from './Tunnels.module.css';

const { Step } = Steps;
const { TextArea } = Input;

const fallbackEngines: TunnelEngineInfo[] = [
  { name: 'gre-frp', label: 'GRE+FRP', description: 'تونل GRE همراه با FRP', requires_gre: true, binary: 'frps/frpc', protocols: ['tcp', 'udp'], ready: true },
  { name: 'gre-link', label: 'GRE Link', description: 'تونل مستقیم GRE', requires_gre: true, binary: '-', protocols: ['tcp', 'udp'], ready: true },
  { name: 'backhaul', label: 'Backhaul', description: 'تونل Backhaul', requires_gre: false, binary: 'backhaul', protocols: ['tcp', 'udp'], ready: true },
  { name: 'xray', label: 'Xray', description: 'تونل Xray', requires_gre: false, binary: 'xray', protocols: ['tcp', 'udp'], ready: true },
];

const defaultAutopilot: AutopilotConfig = {
  enabled: false,
  check_interval_sec: 60,
  failure_threshold: 3,
  recovery_threshold: 2,
  min_latency_ms: 0,
  max_latency_ms: 500,
  max_loss_pct: 10,
  preferred_carriers: [],
  allowed_carriers: [],
  cooldown_sec: 300,
  notify_on_switch: true,
};

const defaultDownload: DownloadConfig = {
  enabled: false,
  address: '',
  network: 'xhttp',
  security: 'reality',
  sni: '',
  fp: 'chrome',
  public_key: '',
  short_id: '',
  spider_x: '/',
  path: '/',
  host: '',
  mode: 'auto',
};

const Tunnels: React.FC = () => {
  const [selectedTunnel, setSelectedTunnel] = useState<Tunnel | null>(null);
  const [modalVisible, setModalVisible] = useState(false);
  const [modalMode, setModalMode] = useState<'create' | 'edit'>('create');
  const [form] = Form.useForm();
  const [autopilotModalVisible, setAutopilotModalVisible] = useState(false);
  const [downloadModalVisible, setDownloadModalVisible] = useState(false);
  const [healthModalVisible, setHealthModalVisible] = useState(false);
  const [autopilotForm] = Form.useForm();
  const [downloadForm] = Form.useForm();
  const [searchText, setSearchText] = useState('');
  const [wizardStep, setWizardStep] = useState(0);

  const { tunnels, loading, refetch } = useTunnels(true);
  const { nodes } = useNodes();
  const { engines: apiEngines, loading: enginesLoading } = useTunnelEngines();
  const engines = apiEngines.length > 0 ? apiEngines : fallbackEngines;
  const { health } = useTunnelHealth(healthModalVisible ? selectedTunnel?.id : undefined);

  const { execute: createTunnel } = useCreateTunnel();
  const { execute: updateTunnel } = useUpdateTunnel();
  const { execute: deleteTunnel } = useDeleteTunnel();
  const { execute: startTunnel } = useStartTunnel();
  const { execute: stopTunnel } = useStopTunnel();
  const { execute: restartTunnel } = useRestartTunnel();
  const { execute: updateAutopilotConfig } = useUpdateAutopilotConfig();
  const { execute: updateDownloadConfig } = useUpdateDownloadConfig();
  const { execute: syncWithXUI } = useSyncWithXUI();

  const openCreateModal = () => {
    form.resetFields();
    form.setFieldsValue({
      engine: 'gre-frp',
      protocol: 'tcp',
      target_host: '127.0.0.1',
      auto_start: true,
      auto_restart: true,
    });
    setSelectedTunnel(null);
    setWizardStep(0);
    setModalMode('create');
    setModalVisible(true);
  };

  const editTunnel = (tunnel: Tunnel) => {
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
    setWizardStep(0);
    setModalMode('edit');
    setModalVisible(true);
  };

  const viewTunnel = (tunnel: Tunnel) => {
    Modal.info({
      title: `اطلاعات تونل: ${tunnel.name}`,
      width: 640,
      content: (
        <AntDescriptions column={1} size="small" style={{ marginTop: 12 }}>
          <AntDescriptions.Item label="شناسه">{tunnel.id}</AntDescriptions.Item>
          <AntDescriptions.Item label="سرور">{tunnel.node_id}</AntDescriptions.Item>
          <AntDescriptions.Item label="موتور">{getEngineLabel(tunnel.engine)}</AntDescriptions.Item>
          <AntDescriptions.Item label="پروتکل">{tunnel.protocol}</AntDescriptions.Item>
          <AntDescriptions.Item label="پورت عمومی">{tunnel.public_port}</AntDescriptions.Item>
          <AntDescriptions.Item label="مقصد">{tunnel.target_host}:{tunnel.target_port}</AntDescriptions.Item>
          <AntDescriptions.Item label="وضعیت">{getStatusText(tunnel.status)}</AntDescriptions.Item>
        </AntDescriptions>
      ),
    });
  };

  const confirmDelete = (tunnel: Tunnel) => {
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
        } catch {
          // error already shown by hook
        }
      },
    });
  };

  const handleStart = async (tunnel: Tunnel) => {
    try { await startTunnel(tunnel.id); refetch(); } catch { /* handled */ }
  };
  const handleStop = async (tunnel: Tunnel) => {
    try { await stopTunnel(tunnel.id); refetch(); } catch { /* handled */ }
  };
  const handleRestart = async (tunnel: Tunnel) => {
    try { await restartTunnel(tunnel.id); refetch(); } catch { /* handled */ }
  };
  const handleSync = async (tunnel: Tunnel) => {
    try { await syncWithXUI(tunnel.id); refetch(); } catch { /* handled */ }
  };

  const openAutopilotModal = (tunnel: Tunnel) => {
    setSelectedTunnel(tunnel);
    const cfg = ((tunnel.engine_config && (tunnel.engine_config as any).autopilot) || defaultAutopilot) as AutopilotConfig;
    autopilotForm.setFieldsValue({ ...defaultAutopilot, ...cfg });
    setAutopilotModalVisible(true);
  };

  const openDownloadModal = (tunnel: Tunnel) => {
    setSelectedTunnel(tunnel);
    const cfg = ((tunnel.engine_config && (tunnel.engine_config as any).download) || defaultDownload) as DownloadConfig;
    downloadForm.setFieldsValue({ ...defaultDownload, ...cfg });
    setDownloadModalVisible(true);
  };

  const openHealthModal = (tunnel: Tunnel) => {
    setSelectedTunnel(tunnel);
    setHealthModalVisible(true);
  };

  const handleAutopilotSubmit = async () => {
    try {
      const values = await autopilotForm.validateFields();
      if (selectedTunnel) {
        await updateAutopilotConfig({ id: selectedTunnel.id, data: values as AutopilotConfig });
        setAutopilotModalVisible(false);
        refetch();
      }
    } catch { /* handled */ }
  };

  const handleDownloadSubmit = async () => {
    try {
      const values = await downloadForm.validateFields();
      if (selectedTunnel) {
        await updateDownloadConfig({ id: selectedTunnel.id, data: values as DownloadConfig });
        setDownloadModalVisible(false);
        refetch();
      }
    } catch { /* handled */ }
  };

  const handleWizardSubmit = async () => {
    try {
      const values = await form.validateFields();
      let engineConfig: Record<string, any> = {};
      if (values.engine_config) {
        try {
          engineConfig = JSON.parse(values.engine_config);
        } catch {
          Modal.error({ title: 'خطا', content: 'فرمت JSON تنظیمات موتور نامعتبر است.' });
          return;
        }
      }
      const data = {
        ...values,
        engine_config: engineConfig,
        public_port: Number(values.public_port),
        target_port: values.target_port ? Number(values.target_port) : undefined,
        auto_start: !!values.auto_start,
        auto_restart: !!values.auto_restart,
      };
      if (modalMode === 'create') {
        await createTunnel(data as any);
      } else if (selectedTunnel) {
        await updateTunnel({ id: selectedTunnel.id, data: data as any });
      }
      setModalVisible(false);
      form.resetFields();
      setWizardStep(0);
      refetch();
    } catch {
      // handled by hook or validation
    }
  };

  const nextStep = async () => {
    try {
      await form.validateFields();
      setWizardStep(s => Math.min(s + 1, 3));
    } catch { /* validation errors shown */ }
  };
  const prevStep = () => setWizardStep(s => Math.max(s - 1, 0));

  const filteredTunnels = tunnels.filter(tunnel =>
    tunnel.name.toLowerCase().includes(searchText.toLowerCase()) ||
    tunnel.id.toLowerCase().includes(searchText.toLowerCase()) ||
    (tunnel.target_host || '').toLowerCase().includes(searchText.toLowerCase())
  );

  const columns: ColumnsType<Tunnel> = [
    {
      title: 'نام',
      dataIndex: 'name',
      key: 'name',
      width: 200,
      render: (text: string, record) => (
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
      width: 140,
      render: (val: string) => (val ? val.slice(0, 12) + '...' : '-'),
    },
    {
      title: 'پورت',
      dataIndex: 'public_port',
      key: 'port',
      width: 90,
    },
    {
      title: 'مقصد',
      key: 'target',
      width: 180,
      render: (_, record) => `${record.target_host || '-'}:${record.target_port ?? '-'}`,
    },
    {
      title: 'وضعیت',
      dataIndex: 'status',
      key: 'status',
      width: 110,
      render: (val: string) => <Tag color={getStatusColor(val)}>{getStatusText(val)}</Tag>,
    },
    {
      title: 'تاخیر',
      dataIndex: 'latency_ms',
      key: 'latency',
      width: 100,
      render: (val?: number) => (val ? `${val.toFixed(0)} ms` : '-'),
    },
    {
      title: 'اکشن‌ها',
      key: 'actions',
      width: 150,
      fixed: 'right',
      render: (_, record) => {
        const menuItems: MenuProps['items'] = [
          { label: 'شروع', key: 'start', icon: <CaretRightOutlined />, onClick: () => handleStart(record) },
          { label: 'توقف', key: 'stop', icon: <StopOutlined />, onClick: () => handleStop(record) },
          { label: 'ری‌استارت', key: 'restart', icon: <ReloadOutlined />, onClick: () => handleRestart(record) },
          { type: 'divider' },
          { label: 'اتوپایلوت', key: 'autopilot', icon: <SettingOutlined />, onClick: () => openAutopilotModal(record) },
          { label: 'دانلود مستقیم', key: 'download', icon: <DownloadOutlined />, onClick: () => openDownloadModal(record) },
          { label: 'سلامت تونل', key: 'health', icon: <DashboardOutlined />, onClick: () => openHealthModal(record) },
          { label: 'همگام‌سازی ۳x-ui', key: 'sync', icon: <SyncOutlined />, onClick: () => handleSync(record) },
          { type: 'divider' },
          { label: 'حذف', key: 'delete', icon: <DeleteOutlined />, danger: true, onClick: () => confirmDelete(record) },
        ];
        return (
          <Space size="small">
            <Button type="link" icon={<EyeOutlined />} size="small" onClick={() => viewTunnel(record)} />
            <Button type="link" icon={<SettingOutlined />} size="small" onClick={() => editTunnel(record)} />
            <Dropdown menu={{ items: menuItems }} trigger={['click']}>
              <Button type="link" icon={<SettingOutlined />} size="small" />
            </Dropdown>
          </Space>
        );
      },
    },
  ];

  const wizardSteps = [
    { title: 'موتور', description: 'انتخاب موتور و پروتکل' },
    { title: 'پیکربندی', description: 'تنظیمات پایه تونل' },
    { title: 'پیشرفته', description: 'تنظیمات پیشرفته' },
    { title: 'تایید', description: 'مرور و ایجاد تونل' },
  ];

  return (
    <div className={styles.tunnelsPage}>
      <div className={styles.pageHeader}>
        <div>
          <h1>تونل‌ها</h1>
          <p style={{ color: '#8c8c8c', margin: '4px 0 0' }}>ساخت، مدیریت و نظارت بر تونل‌های ارتباطی</p>
        </div>
        <Space>
          <Button icon={<ReloadOutlined />} onClick={() => refetch()} loading={loading} />
          <Button icon={<PlusOutlined />} onClick={openCreateModal} type="primary">
            تونل جدید
          </Button>
        </Space>
      </div>

      <Tabs
        defaultActiveKey="list"
        items={[
          {
            key: 'list',
            label: 'لیست تونل‌ها',
            children: (
              <>
                <div style={{ marginBottom: 16 }}>
                  <Space>
                    <Input.Search
                      placeholder="جستجوی تونل‌ها..."
                      value={searchText}
                      onChange={e => setSearchText(e.target.value)}
                      style={{ width: 300 }}
                      allowClear
                      enterButton
                    />
                    <span style={{ color: '#8c8c8c' }}>مجموع {filteredTunnels.length} تونل</span>
                  </Space>
                </div>
                <Card>
                  <Table
                    columns={columns}
                    dataSource={filteredTunnels}
                    loading={loading}
                    rowKey="id"
                    pagination={{ pageSize: 20, showSizeChanger: true, showTotal: total => `مجموع ${total} تونل` }}
                    scroll={{ x: 1100 }}
                  />
                </Card>
              </>
            ),
          },
          {
            key: 'engines',
            label: 'موتورهای تونل',
            children: (
              <Card>
                {enginesLoading ? (
                  <Spin />
                ) : (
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
                            <strong>پروتکل‌ها:</strong> {engine.protocols?.join(', ')}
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
            ),
          },
        ]}
      />

      <Modal
        title={modalMode === 'create' ? 'ساخت تونل جدید' : 'ویرایش تونل'}
        open={modalVisible}
        onOk={wizardStep === 3 ? handleWizardSubmit : nextStep}
        onCancel={() => { setModalVisible(false); form.resetFields(); setWizardStep(0); }}
        confirmLoading={false}
        width={680}
        destroyOnClose
        footer={[
          wizardStep > 0 && <Button key="prev" onClick={prevStep}>قبلی</Button>,
          wizardStep < 3 ? (
            <Button key="next" type="primary" onClick={nextStep}>مرحله بعد</Button>
          ) : (
            <Button key="submit" type="primary" onClick={handleWizardSubmit}>
              {modalMode === 'create' ? 'ایجاد تونل' : 'ذخیره تغییرات'}
            </Button>
          ),
        ]}
      >
        <Steps current={wizardStep} direction="vertical" className={styles.wizardSteps}>
          {wizardSteps.map((step, i) => (
            <Step key={i} title={step.title} description={step.description} />
          ))}
        </Steps>

        <Form form={form} layout="vertical" id="tunnel-form">
          {wizardStep === 0 && (
            <>
              <Alert
                message="انتخاب موتور تونل مناسب"
                description="هر موتور ویژگی‌های منحصر به فردی دارد. برای ایران معمولاً GRE+FRP یا Xray توصیه می‌شود."
                type="info"
                style={{ marginBottom: 16 }}
              />
              <Form.Item name="engine" label="موتور تونل" rules={[{ required: true, message: 'موتور را انتخاب کنید' }]}>
                <Select placeholder="انتخاب موتور" style={{ width: '100%' }}>
                  {engines.map(e => (
                    <Select.Option key={e.name} value={e.name} disabled={!e.ready}>
                      {e.label} ({e.name}) {e.requires_gre ? '(نیاز به GRE)' : ''}
                    </Select.Option>
                  ))}
                </Select>
              </Form.Item>
              <Form.Item name="protocol" label="پروتکل" initialValue="tcp" rules={[{ required: true }]}>
                <Select style={{ width: '100%' }}>
                  <Select.Option value="tcp">TCP</Select.Option>
                  <Select.Option value="udp">UDP</Select.Option>
                </Select>
              </Form.Item>
            </>
          )}

          {wizardStep === 1 && (
            <>
              <Form.Item name="name" label="نام تونل" rules={[{ required: true, message: 'نام تونل الزامی است' }]}>
                <Input placeholder="مثال: frankfurt-to-iran" />
              </Form.Item>
              <Form.Item name="node_id" label="سرور مقصد" rules={[{ required: true, message: 'سرور را انتخاب کنید' }]}>
                <Select placeholder="انتخاب سرور" style={{ width: '100%' }}>
                  {nodes.map(node => (
                    <Select.Option key={node.id} value={node.id} disabled={!node.enabled}>
                      {node.name} ({node.public_ip})
                    </Select.Option>
                  ))}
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
            </>
          )}

          {wizardStep === 2 && (
            <>
              <Form.Item name="auto_start" valuePropName="checked">
                <Switch checkedChildren="شروع خودکار" unCheckedChildren="شروع دستی" />
              </Form.Item>
              <Form.Item name="auto_restart" valuePropName="checked">
                <Switch checkedChildren="ری‌استارت خودکار" unCheckedChildren="غیرفعال" />
              </Form.Item>
              <Form.Item name="engine_config" label="تنظیمات موتور (JSON)">
                <TextArea rows={8} placeholder='{"gre_cover": "wss", "frp_transport": "tcp"}' />
              </Form.Item>
            </>
          )}

          {wizardStep === 3 && (
            <Descriptions column={1} title="مرور نهایی" className={styles.reviewDesc}>
              <Descriptions.Item label="نام تونل">{form.getFieldValue('name')}</Descriptions.Item>
              <Descriptions.Item label="موتور">{form.getFieldValue('engine')}</Descriptions.Item>
              <Descriptions.Item label="پروتکل">{form.getFieldValue('protocol')}</Descriptions.Item>
              <Descriptions.Item label="پورت عمومی">{form.getFieldValue('public_port')}</Descriptions.Item>
              <Descriptions.Item label="مقصد">
                {form.getFieldValue('target_host')}:{form.getFieldValue('target_port')}
              </Descriptions.Item>
              <Descriptions.Item label="شروع خودکار">
                {form.getFieldValue('auto_start') ? 'بله' : 'خیر'}
              </Descriptions.Item>
            </Descriptions>
          )}
        </Form>
      </Modal>

      <Modal
        title="تنظیمات اتوپایلوت"
        open={autopilotModalVisible}
        onOk={handleAutopilotSubmit}
        onCancel={() => setAutopilotModalVisible(false)}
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

      <Modal
        title="تنظیمات دانلود مستقیم (XHTTP)"
        open={downloadModalVisible}
        onOk={handleDownloadSubmit}
        onCancel={() => setDownloadModalVisible(false)}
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
          <Form.Item name="sni" label="SNI"><Input placeholder="www.example.com" /></Form.Item>
          <Form.Item name="fp" label="Fingerprint" initialValue="chrome"><Input placeholder="chrome" /></Form.Item>
          <Form.Item name="public_key" label="کلید عمومی"><Input placeholder="کلید عمومی REALITY" /></Form.Item>
          <Form.Item name="short_id" label="Short ID"><Input placeholder="short-id" /></Form.Item>
          <Form.Item name="spider_x" label="SpiderX" initialValue="/"><Input placeholder="/" /></Form.Item>
        </Form>
      </Modal>

      <Modal
        title="سلامت تونل"
        open={healthModalVisible}
        onCancel={() => setHealthModalVisible(false)}
        width={760}
        destroyOnClose
        footer={null}
      >
        {health ? (
          <Descriptions column={2} bordered size="small">
            <Descriptions.Item label="وضعیت کلی">{health.overall}</Descriptions.Item>
            <Descriptions.Item label="حامل فعال">{health.active_carrier || '-'}</Descriptions.Item>
            <Descriptions.Item label="آپ‌تایم">{formatDuration(health.uptime_sec)}</Descriptions.Item>
            <Descriptions.Item label="دریافت/ارسال">{formatBytes(health.rx_bytes)} / {formatBytes(health.tx_bytes)}</Descriptions.Item>
            {health.carriers?.map(carrier => (
              <Descriptions.Item key={`${carrier.engine}-${carrier.cover || ''}`} label={getEngineLabel(carrier.engine)}>
                <Tag color={carrier.reachable ? 'success' : 'error'}>{carrier.reachable ? 'در دسترس' : 'قطع'}</Tag>
                {carrier.latency_ms ? `${carrier.latency_ms.toFixed(0)} ms` : ''}
              </Descriptions.Item>
            ))}
          </Descriptions>
        ) : (
          <Spin tip="در حال دریافت اطلاعات سلامت..." />
        )}
      </Modal>
    </div>
  );
};

function formatBytes(bytes: number): string {
  if (!bytes) return '0 B';
  const k = 1024;
  const sizes = ['B', 'KB', 'MB', 'GB', 'TB'];
  const i = Math.min(Math.floor(Math.log(bytes) / Math.log(k)), sizes.length - 1);
  return `${parseFloat((bytes / Math.pow(k, i)).toFixed(1))} ${sizes[i]}`;
}

function formatDuration(seconds: number): string {
  const days = Math.floor(seconds / 86400);
  const hours = Math.floor((seconds % 86400) / 3600);
  const minutes = Math.floor((seconds % 3600) / 60);
  if (days > 0) return `${days} روز و ${hours} ساعت`;
  if (hours > 0) return `${hours} ساعت و ${minutes} دقیقه`;
  return `${minutes} دقیقه`;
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
    case 'running': return 'در حال اجرا';
    case 'stopped': return 'متوقف';
    case 'degraded': return 'ناقص';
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

export default Tunnels;
