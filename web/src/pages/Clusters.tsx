import React, { useState } from 'react';
import {
  Card, Table, Button, Modal, Form, Input, InputNumber, Select,
  Space, Tag, Dropdown, Alert, Descriptions, Steps, Switch,
} from 'antd';
import type { ColumnsType } from 'antd/es/table';
import type { MenuProps } from 'antd';
import {
  PlusOutlined, DeleteOutlined, ReloadOutlined,
  SettingOutlined, EyeOutlined, CaretRightOutlined, StopOutlined,
} from '@ant-design/icons';
import {
  useClusters, useCreateCluster, useUpdateCluster, useDeleteCluster, useNodes,
} from '@hooks/useData';
import type { ClusterConfig } from '@types';
import styles from './Clusters.module.css';

const { Step } = Steps;

const Clusters: React.FC = () => {
  const [selectedCluster, setSelectedCluster] = useState<ClusterConfig | null>(null);
  const [modalVisible, setModalVisible] = useState(false);
  const [modalMode, setModalMode] = useState<'create' | 'edit'>('create');
  const [form] = Form.useForm();
  const [wizardStep, setWizardStep] = useState(0);

  const { clusters, loading, refetch } = useClusters();
  const { nodes } = useNodes();
  const { execute: createCluster } = useCreateCluster();
  const { execute: updateCluster } = useUpdateCluster();
  const { execute: deleteCluster } = useDeleteCluster();

  const openCreateModal = () => {
    form.resetFields();
    form.setFieldsValue({
      strategy: 'failover',
      max_concurrent: 0,
      sticky_timeout_sec: 300,
      health_check_sec: 30,
      enabled: true,
    });
    setSelectedCluster(null);
    setWizardStep(0);
    setModalMode('create');
    setModalVisible(true);
  };

  const editCluster = (cluster: ClusterConfig) => {
    setSelectedCluster(cluster);
    form.setFieldsValue({
      name: cluster.name,
      strategy: cluster.strategy,
      hub_port: cluster.hub_port,
      max_concurrent: cluster.max_concurrent,
      sticky_timeout_sec: cluster.sticky_timeout_sec,
      health_check_sec: cluster.health_check_sec,
      enabled: cluster.enabled,
      nodes: cluster.nodes?.map(n => n.node_id) || [],
    });
    setWizardStep(0);
    setModalMode('edit');
    setModalVisible(true);
  };

  const viewCluster = (cluster: ClusterConfig) => {
    Modal.info({
      title: `اطلاعات کلاستر: ${cluster.name}`,
      width: 620,
      content: (
        <Descriptions column={1} size="small" style={{ marginTop: 12 }}>
          <Descriptions.Item label="شناسه">{cluster.id}</Descriptions.Item>
          <Descriptions.Item label="استراتژی">{getStrategyLabel(cluster.strategy)}</Descriptions.Item>
          <Descriptions.Item label="پورت هاب">{cluster.hub_port}</Descriptions.Item>
          <Descriptions.Item label="حداکثر اتصال همزمان">{cluster.max_concurrent || 'نامحدود'}</Descriptions.Item>
          <Descriptions.Item label="تایم‌اوت Sticky">{cluster.sticky_timeout_sec} ثانیه</Descriptions.Item>
          <Descriptions.Item label="فاصله چک سلامت">{cluster.health_check_sec} ثانیه</Descriptions.Item>
          <Descriptions.Item label="وضعیت">{cluster.enabled ? 'فعال' : 'غیرفعال'}</Descriptions.Item>
          <Descriptions.Item label="سرورها">{cluster.nodes?.length || 0}</Descriptions.Item>
        </Descriptions>
      ),
    });
  };

  const confirmDelete = (cluster: ClusterConfig) => {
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
        } catch {
          // handled by hook
        }
      },
    });
  };

  const toggleCluster = async (cluster: ClusterConfig) => {
    try {
      await updateCluster({ id: cluster.id, data: { enabled: !cluster.enabled } });
      refetch();
    } catch {
      // handled by hook
    }
  };

  const handleWizardSubmit = async () => {
    try {
      const values = await form.validateFields();
      const nodeIds: string[] = values.nodes || [];
      const existing = selectedCluster?.nodes || [];
      const data = {
        name: values.name,
        strategy: values.strategy,
        hub_port: Number(values.hub_port),
        max_concurrent: Number(values.max_concurrent ?? 0),
        sticky_timeout_sec: Number(values.sticky_timeout_sec ?? 300),
        health_check_sec: Number(values.health_check_sec ?? 30),
        enabled: values.enabled !== false,
        nodes: nodeIds.map(nodeId => {
          const found = existing.find(n => n.node_id === nodeId);
          return {
            node_id: nodeId,
            weight: found?.weight ?? 1,
            priority: found?.priority ?? 1,
            max_conns: found?.max_conns ?? 0,
            enabled: found?.enabled ?? true,
            backup_only: found?.backup_only ?? false,
          };
        }),
      };
      if (modalMode === 'create') {
        await createCluster(data as any);
      } else if (selectedCluster) {
        await updateCluster({ id: selectedCluster.id, data: data as any });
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
    } catch {
      // validation errors shown
    }
  };
  const prevStep = () => setWizardStep(s => Math.max(s - 1, 0));

  const columns: ColumnsType<ClusterConfig> = [
    { title: 'نام', dataIndex: 'name', key: 'name', width: 180 },
    {
      title: 'استراتژی',
      dataIndex: 'strategy',
      key: 'strategy',
      width: 140,
      render: (val: string) => <Tag color={getStrategyColor(val)}>{getStrategyLabel(val)}</Tag>,
    },
    { title: 'پورت هاب', dataIndex: 'hub_port', key: 'hub_port', width: 100 },
    {
      title: 'وضعیت',
      dataIndex: 'enabled',
      key: 'enabled',
      width: 100,
      render: (val: boolean) => <Tag color={val ? 'success' : 'default'}>{val ? 'فعال' : 'غیرفعال'}</Tag>,
    },
    {
      title: 'سرورها',
      key: 'nodes_count',
      width: 90,
      render: (_, record) => record.nodes?.length || 0,
    },
    {
      title: 'اکشن‌ها',
      key: 'actions',
      width: 150,
      fixed: 'right',
      render: (_, record) => {
        const menuItems: MenuProps['items'] = [
          {
            label: record.enabled ? 'غیرفعال' : 'فعال',
            key: 'toggle',
            icon: record.enabled ? <StopOutlined /> : <CaretRightOutlined />,
            onClick: () => toggleCluster(record),
          },
          { type: 'divider' },
          {
            label: 'حذف',
            key: 'delete',
            icon: <DeleteOutlined />,
            danger: true,
            onClick: () => confirmDelete(record),
          },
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
      },
    },
  ];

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
          <p style={{ color: '#8c8c8c', margin: '4px 0 0' }}>
            مدیریت کلاسترهای تونل برای Failover، Load Balancing و High Availability
          </p>
        </div>
        <Space>
          <Button icon={<ReloadOutlined />} onClick={() => refetch()} loading={loading} />
          <Button icon={<PlusOutlined />} onClick={openCreateModal} type="primary">
            کلاستر جدید
          </Button>
        </Space>
      </div>

      <Card>
        <Table
          columns={columns}
          dataSource={clusters}
          loading={loading}
          rowKey="id"
          pagination={{ pageSize: 20, showSizeChanger: true, showTotal: total => `مجموع ${total} کلاستر` }}
          scroll={{ x: 800 }}
        />
      </Card>

      <Modal
        title={modalMode === 'create' ? 'ساخت کلاستر جدید' : 'ویرایش کلاستر'}
        open={modalVisible}
        onOk={wizardStep === 3 ? handleWizardSubmit : nextStep}
        onCancel={() => { setModalVisible(false); form.resetFields(); setWizardStep(0); }}
        width={680}
        destroyOnClose
        footer={[
          wizardStep > 0 && <Button key="prev" onClick={prevStep}>قبلی</Button>,
          wizardStep < 3 ? (
            <Button key="next" type="primary" onClick={nextStep}>مرحله بعد</Button>
          ) : (
            <Button key="submit" type="primary" onClick={handleWizardSubmit}>
              {modalMode === 'create' ? 'ایجاد کلاستر' : 'ذخیره تغییرات'}
            </Button>
          ),
        ]}
      >
        <Steps current={wizardStep} direction="vertical" className={styles.wizardSteps}>
          {wizardSteps.map((step, i) => (
            <Step key={i} title={step.title} description={step.description} />
          ))}
        </Steps>

        <Form form={form} layout="vertical" id="cluster-form">
          {wizardStep === 0 && (
            <>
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
            </>
          )}

          {wizardStep === 1 && (
            <>
              <Alert message="حداقل یک سرور باید انتخاب شود" type="info" style={{ marginBottom: 16 }} />
              <Form.Item
                name="nodes"
                label="سرورهای عضو"
                rules={[{ required: true, message: 'حداقل یک سرور انتخاب کنید' }]}
              >
                <Select mode="multiple" placeholder="انتخاب سرورها" style={{ width: '100%' }}>
                  {nodes.map(node => (
                    <Select.Option key={node.id} value={node.id} disabled={!node.enabled}>
                      {node.name} ({node.public_ip}) {node.online ? '✓' : '✗'}
                    </Select.Option>
                  ))}
                </Select>
              </Form.Item>
            </>
          )}

          {wizardStep === 2 && (
            <>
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
                <Switch checkedChildren="فعال" unCheckedChildren="غیرفعال" />
              </Form.Item>
            </>
          )}

          {wizardStep === 3 && (
            <Descriptions column={1} title="مرور نهایی" className={styles.reviewDesc}>
              <Descriptions.Item label="نام کلاستر">{form.getFieldValue('name')}</Descriptions.Item>
              <Descriptions.Item label="استراتژی">{getStrategyLabel(form.getFieldValue('strategy') || '')}</Descriptions.Item>
              <Descriptions.Item label="پورت هاب">{form.getFieldValue('hub_port')}</Descriptions.Item>
              <Descriptions.Item label="تعداد سرورها">{form.getFieldValue('nodes')?.length || 0}</Descriptions.Item>
              <Descriptions.Item label="فعال">{form.getFieldValue('enabled') === false ? 'خیر' : 'بله'}</Descriptions.Item>
            </Descriptions>
          )}
        </Form>
      </Modal>
    </div>
  );
};

function getStrategyLabel(strategy: string): string {
  const labels: Record<string, string> = {
    failover: 'Failover',
    balance: 'Balance',
    sticky: 'Sticky',
    least_latency: 'Least Latency',
    least_conns: 'Least Connections',
  };
  return labels[strategy] || strategy;
}

function getStrategyColor(strategy: string): string {
  const colors: Record<string, string> = {
    failover: 'blue',
    balance: 'green',
    sticky: 'gold',
    least_latency: 'purple',
    least_conns: 'magenta',
  };
  return colors[strategy] || 'default';
}

export default Clusters;
