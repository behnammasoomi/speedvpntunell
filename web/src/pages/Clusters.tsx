import React, { useState } from 'react';
import { 
  Card, Table, Button, Modal, Form, Input, InputNumber, Select, 
  Space, Tag, Spin, Dropdown, Menu, Popconfirm, Tooltip,
  Alert, Divider, Steps, Step, Descriptions, Grid, Row, Col
} from 'antd';
import {
  PlusOutlined, EditOutlined, DeleteOutlined, ReloadOutlined,
  SettingOutlined, EyeOutlined, PlayOutlined, StopOutlined,
  ReloadOutlined as ReloadIcon, CheckCircleOutlined, CloseCircleOutlined,
  ExclamationCircleOutlined, ClusterOutlined, LinkOutlined
} from '@ant-design/icons';
import { useTranslation } from 'react-i18next';
import { 
  useClusters, useCreateCluster, useUpdateCluster, useDeleteCluster,
  useNodes
} from '@hooks/useData';
import { type ClusterConfig, type ClusterNode, type ClusterStrategy, type Node } from '@types';
import { formatNumber } from '@utils/format';
import styles from './Clusters.module.css';

const { Item } = Menu;

const Clusters: React.FC = () => {
  const { t } = useTranslation();
  const [selectedCluster, setSelectedCluster] = useState<any>(null);
  const [modalVisible, setModalVisible] = useState(false);
  const [modalMode, setModalMode] = useState<'create' | 'edit'>('create');
  const [form] = Form.useForm();
  const [wizardStep, setWizardStep] = useState(0);
  const [wizardData, setWizardData] = useState<any>({});
  
  const { clusters, loading, refetch } = useClusters();
  const { nodes } = useNodes(false);
  
  const [createCluster] = useCreateCluster();
  const [updateCluster] = useUpdateCluster();
  const [deleteCluster] = useDeleteCluster();

  const columns = [
    {
      title: 'نام',
      dataIndex: 'name',
      key: 'name',
      width: 180,
    },
    {
      title: 'استراتژی',
      dataIndex: 'strategy',
      key: 'strategy',
      width: 120,
      render: (val: ClusterStrategy) => (
        <Tag color={getStrategyColor(val)}>
          {getStrategyLabel(val)}
        </Tag>
      ),
    },
    {
      title: 'پورت هاب',
      dataIndex: 'hub_port',
      key: 'hub_port',
      width: 100,
    },
    {
      title: 'وضعیت',
      dataIndex: 'enabled',
      key: 'enabled',
      width: 80,
      render: (val: boolean) => (
        <Tag color={val ? 'success' : 'default'}>
          {val ? 'فعال' : 'غیرفعال'}
        </Tag>
      ),
    },
    {
      title: 'سرورها',
      key: 'nodes_count',
      width: 80,
      render: (_: any, record: any) => record.nodes?.length || 0,
    },
    {
      title: 'اکشن‌ها',
      key: 'actions',
      width: 200,
      fixed: 'right',
      render: (_: any, record: any) => (
        <Space size="small">
          <Button type="link" icon={<EyeOutlined />} size="small" onClick={() => viewCluster(record)} />
          <Button type="link" icon={<SettingOutlined />} size="small" onClick={() => editCluster(record)} />
          <Dropdown overlay={({
            items: [
              { label: 'فعال/غیرفعال', key: 'toggle', icon: record.enabled ? <StopOutlined /> : <PlayOutlined />, onClick: () => toggleCluster(record) },
              { type: 'divider' },
              { label: 'حذف', key: 'delete', icon: <DeleteOutlined />, danger: true, onClick: () => confirmDelete(record) },
            ]
          })}
            trigger={['click']}
          >
            <Button type="link" icon={<SettingOutlined />} size="small" />
          </Dropdown>
        </Space>
      ),
    },
  ];

  const openCreateModal = () => {
    form.resetFields();
    setSelectedCluster(null);
    setWizardStep(0);
    setWizardData({});
    setModalMode('create');
    setModalVisible(true);
  };

  const editCluster = (cluster: any) => {
    setSelectedCluster(cluster);
    form.setFieldsValue({
      name: cluster.name,
      strategy: cluster.strategy,
      hub_port: cluster.hub_port,
      max_concurrent: cluster.max_concurrent,
      sticky_timeout_sec: cluster.sticky_timeout_sec,
      health_check_sec: cluster.health_check_sec,
      enabled: cluster.enabled,
      nodes: cluster.nodes?.map((n: ClusterNode) => n.node_id) || [],
    });
    setModalMode('edit');
    setModalVisible(true);
  };

  const viewCluster = (cluster: any) => {
    // Navigate to detail
  };

  const confirmDelete = (cluster: any) => {
    Modal.confirm({
      title: 'حذف کلاستر',
      content: `آیا مطمئن هستید که می‌خواهید کلاستر "${cluster.name}" حذف شود؟`,
      okText: 'حذف',
      okType: 'danger',
      cancelText: 'انصراف',
      onOk: async () => {
        try {
          await deleteCluster(cluster.id);
          refetch();
        } catch (e) {}
      },
    });
  };

  const toggleCluster = async (cluster: any) => {
    try {
      await updateCluster({ id: cluster.id, data: { enabled: !cluster.enabled } });
      refetch();
    } catch (e) {}
  };

  const wizardSteps = [
    { title: 'اطلاعات پایه', description: 'نام، استراتژی و پورت' },
    { title: 'سرورها', description: 'انتخاب سرورهای عضو' },
    { title: 'پیکربندی', description: 'تنظیمات پیشرفته' },
    { title: 'تایید', description: 'مرور و ایجاد' },
  ];

  return (
    <div className={styles.clustersPage}>
      <div className={styles.pageHeader}>
        <div>
          <h1>کلاسترها</h1>
          <p style={{ color: '#8c8c8c', margin: '4px 0 0' }}>مدیریت کلاسترهای تونل برای Failover، Load Balancing و High Availability</p>
        </div>
        <Space>
          <Button icon={<ReloadOutlined />} onClick={refetch} loading={loading} />
          <Button icon={<PlusOutlined />} onClick={openCreateModal} type="primary">
            کلاستر جدید
          </Button>
        </Space>
      </div>

      <Card bordered={false}>
        <Table
          columns={[
            { title: 'نام', dataIndex: 'name', key: 'name', width: 180 },
            { title: 'استراتژی', dataIndex: 'strategy', key: 'strategy', width: 120, render: (val: string) => <Tag color={getStrategyColor(val)}>{getStrategyLabel(val)}</Tag> },
            { title: 'پورت هاب', dataIndex: 'hub_port', key: 'hub_port', width: 100 },
            { title: 'وضعیت', dataIndex: 'enabled', key: 'enabled', width: 80, render: (val: boolean) => <Tag color={val ? 'success' : 'default'>{val ? 'فعال' : 'غیرفعال'}</Tag> },
            { title: 'سرورها', key: 'nodes_count', width: 80, render: (_: any, record: any) => record.nodes?.length || 0 },
            { title: 'اکشن‌ها', key: 'actions', width: 200, fixed: 'right', render: (_: any, record: any) => {
                const menuItems = [
                  { label: record.enabled ? 'غیرفعال' : 'فعال', key: 'toggle', icon: record.enabled ? <StopOutlined /> : <PlayOutlined />, onClick: () => toggleCluster(record) },
                  { type: 'divider' },
                  { label: 'حذف', key: 'delete', icon: <DeleteOutlined />, danger: true, onClick: () => confirmDelete(record) },
                ];
                return (
                  <Space size="small">
                    <Button type="link" icon={<EyeOutlined />} size="small" onClick={() => viewCluster(record)} />
                    <Button type="link" icon={<SettingOutlined />} size="small" onClick={() => editCluster(record)} />
                    <Dropdown menu={{ items: menuItems }} trigger={['click']}>
                      <Button type="link" icon={<SettingOutlined />} size="small" />
                    </Dropdown>
                  </Space>
                );
              }} />
            )} />
          ],
          dataSource: clusters,
          loading={loading},
          rowKey="id",
          pagination={{ pageSize: 20, showSizeChanger: true, showTotal: (total) => `مجموع ${total} کلاستر` }}
          scroll={{ x: 800 }}
        />
      </Card>

      {/* Create/Edit Modal - Wizard */}
      <Modal
        title={modalMode === 'create' ? 'ساخت کلاستر جدید' : 'ویرایش کلاستر'}
        open={modalVisible}
        onOk={wizardStep === 3 ? () => form.validateFields().then(handleWizardSubmit).catch(() => {}) : () => setWizardStep(s => Math.min(s + 1, 3))}
        onCancel={() => { setModalVisible(false); form.resetFields(); setWizardStep(0); }}
        confirmLoading={false}
        width={680}
        destroyOnClose
        footer={[
          wizardStep > 0 && <Button onClick={() => setWizardStep(s => Math.max(s - 1, 0))}>قبلی</Button>,
          wizardStep < 3 ? <Button type="primary" onClick={() => setWizardStep(s => Math.min(s + 1, 3))}>مرحله بعد</Button> : (
            <Button type="primary" htmlType="submit" form="cluster-form">
              {modalMode === 'create' ? 'ایجاد کلاستر' : 'ذخیره تغییرات'}
            </Button>
          ),
        ]}
      >
        <Form form={form} layout="vertical" id="cluster-form">
          <Steps current={wizardStep} direction="vertical" className={styles.wizardSteps}>
            {[
              { title: 'اطلاعات پایه', description: 'نام، استراتژی و پورت' },
              { title: 'سرورها', description: 'انتخاب سرورهای عضو' },
              { title: 'پیکربندی', description: 'تنظیمات پیشرفته' },
              { title: 'تایید', description: 'مرور و ایجاد' },
            ].map((step, i) => <Step key={i} title={step.title} description={step.description} />)}
          </Steps>
          
          {wizardStep === 0 && (
            <Form form={form} layout="vertical">
              <Form.Item name="name" label="نام کلاستر" rules={[{ required: true, message: 'نام کلاستر الزامی است' }]}>
                <Input placeholder="مثال: production-cluster" />
              </Form.Item>
              
              <Form.Item name="strategy" label="استراتژی توزیع ترافیک" rules={[{ required: true }]}>
                <Select style={{ width: '100%' }}>
                  <Select.Option value="failover">Failover (اولویت‌دهی)</Select.Option>
                  <Select.Option value="balance">Balance (Round Robin)</Select.Option>
                  <Select.Option value="sticky">Sticky (Session Persistence)</Select.Option>
                  <Select.Option value="least_latency">Least Latency (کمترین تاخیر)</Select.Option>
                  <Select.Option value="least_conns">Least Connections (کمترین اتصال)</Select.Option>
                </Select>
              </Form.Item>
              
              <Form.Item name="hub_port" label="پورت عمومی روی سرور ایران" rules={[{ required: true }]}>
                <InputNumber min={1} max={65535} style={{ width: '100%' }} />
              </Form.Item>
              
              <Form.Item name="max_concurrent" label="حداکثر اتصال همزمان (0 = نامحدود)" initialValue={0}>
                <InputNumber min={0} style={{ width: '100%' }} />
              </Form.Item>
              
              <Form.Item name="sticky_timeout_sec" label="تایم‌اوت Sticky (ثانیه)" initialValue={300}>
                <InputNumber min={60} style={{ width: '100%' }} />
              </Form.Item>
              
              <Form.Item name="health_check_sec" label="فاصله چک سلامت (ثانیه)" initialValue={30}>
                <InputNumber min={10} max={300} style={{ width: '100%' }} />
              </Form.Item>
            </Form>
          )}
          
          {/* Step 1: Nodes */}
          {wizardStep === 1 && (
            <Form form={form} layout="vertical">
              <Alert message="حداقل یک سرور باید انتخاب شود" type="info" style={{ marginBottom: 16 }} />
              
              <Form.Item name="nodes" label="سرورهای عضو" rules={[{ required: true, message: 'حداقل یک سرور انتخاب کنید' }]}>
                <Select mode="multiple" placeholder="انتخاب سرورها" style={{ width: '100%' }}>
                  {nodes.map(node => (
                    <Select.Option key={node.id} value={node.id} disabled={!node.enabled}>
                      {node.name} ({node.public_ip}) {node.online ? '✓' : '✗'}
                    </Select.Option>
                  ))}
                </Select>
              </Form.Item>
            </Form>
          )}
          
          {wizardStep === 2 && (
            <Form form={form} layout="vertical">
              <Form.Item name="max_concurrent" label="حداکثر اتصال همزمان (0 = نامحدود)" initialValue={0}>
                <InputNumber min={0} style={{ width: '100%' }} />
              </Form.Item>
              
              <Form.Item name="sticky_timeout_sec" label="تایم‌اوت Sticky (ثانیه)" initialValue={300}>
                <InputNumber min={60} style={{ width: '100%' }} />
              </Form.Item>
              
              <Form.Item name="health_check_sec" label="فاصله چک سلامت (ثانیه)" initialValue={30}>
                <InputNumber min={10} max={300} style={{ width: '100%' }} />
              </Form.Item>
              
              <Form.Item name="enabled" valuePropName="checked">
                <Switch checkedChildren="فعال" unCheckedChildren="غیرفعال" defaultChecked />
              </Form.Item>
            </Form>
          )}
          
          {wizardStep === 3 && (
            <Descriptions column={1} title="مرور نهایی" className={styles.reviewDesc}>
              <Descriptions.Item label="نام کلاستر">{wizardData.name}</Descriptions.Item>
              <Descriptions.Item label="استراتژی">{getStrategyLabel(wizardData.strategy)}</Descriptions.Item>
              <Descriptions.Item label="پورت هاب">{wizardData.hub_port}</Descriptions.Item>
              <Descriptions.Item label="تعداد سرورها">{wizardData.nodes?.length || 0}</Descriptions.Item>
              <Descriptions.Item label="فعال">{wizardData.enabled ? 'بله' : 'خیر'}</Descriptions.Item>
            </Descriptions>
          )}
        </Form>
      </Modal>
    </div>
  );
};

// Helper functions
function getStrategyLabel(strategy: string): string {
  const labels: Record<string, string> = {
    'failover': 'Failover',
    'balance': 'Balance',
    'sticky': 'Sticky',
    'least_latency': 'Least Latency',
    'least_conns': 'Least Connections',
  };
  return labels[strategy] || strategy;
}

function getStrategyColor(strategy: string): string {
  const colors: Record<string, string> = {
    'failover': 'blue',
    'balance': 'green',
    'sticky': 'gold',
    'least_latency': 'purple',
    'least_conns': 'magenta',
  };
  return colors[strategy] || 'default';
}

async function handleWizardSubmit(values: any) {
  // Implementation would call API
}

export default Clusters;