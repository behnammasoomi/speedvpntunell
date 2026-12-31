import React, { useState } from 'react';
import {
  Card, Button, Form, Input, InputNumber, Select,
  Space, Tag, Table, Divider, Row, Col, Statistic, Alert,
} from 'antd';
import type { ColumnsType } from 'antd/es/table';
import {
  CaretRightOutlined, ReloadOutlined,
  SearchOutlined, BarChartOutlined, DashboardOutlined,
} from '@ant-design/icons';
import { useRunPathTest, useRunPathTestBetween, useNodes } from '@hooks/useData';
import type { PathTestConfig, PathTestResult, PathTestResultSummary } from '@types';
import styles from './PathTest.module.css';

const PathTest: React.FC = () => {
  const [config, setConfig] = useState<PathTestConfig>({
    target_hub_ip: '',
    target_node_ip: '',
    engines: ['gre-frp', 'gre-link', 'backhaul', 'xray'],
    covers: ['direct', 'wss', '6to4', '4in6'],
    duration_sec: 30,
    packet_size: 1400,
    interval_ms: 100,
    timeout_sec: 10,
    concurrency: 4,
  });
  const [running, setRunning] = useState(false);
  const [result, setResult] = useState<PathTestResultSummary | null>(null);
  const [history, setHistory] = useState<PathTestResultSummary[]>([]);
  const [hubIP, setHubIP] = useState('');
  const [nodeIP, setNodeIP] = useState('');

  const { nodes } = useNodes(false);
  const { execute: runTest } = useRunPathTest();
  const { execute: runBetween } = useRunPathTestBetween();

  const engines = [
    { value: 'gre-frp', label: 'GRE+FRP' },
    { value: 'gre-link', label: 'GRE Link' },
    { value: 'backhaul', label: 'Backhaul' },
    { value: 'xray', label: 'Xray' },
    { value: 'baqer', label: 'باقر' },
    { value: 'spoof', label: 'اسپوف' },
    { value: 'raket', label: 'راکت' },
    { value: 'sarab', label: 'سراب' },
  ];

  const covers = [
    { value: 'direct', label: 'مستقیم (Protocol 47)' },
    { value: 'wss', label: 'WSS (TLS)' },
    { value: '6to4', label: '6to4 (Protocol 41)' },
    { value: '4in6', label: '4in6 (IPv6)' },
  ];

  const handleRunTest = async () => {
    setRunning(true);
    try {
      const res = await runTest(config);
      if (res) {
        setResult(res);
        setHistory(prev => [res, ...prev.slice(0, 9)]);
      }
    } catch {
      // handled by hook
    } finally {
      setRunning(false);
    }
  };

  const handleRunBetween = async () => {
    if (!hubIP || !nodeIP) {
      return;
    }
    setRunning(true);
    try {
      const res = await runBetween({ hubIP, nodeIP, config });
      if (res) {
        setResult(res);
        setHistory(prev => [res, ...prev.slice(0, 9)]);
      }
    } catch {
      // handled by hook
    } finally {
      setRunning(false);
    }
  };

  const detailColumns: ColumnsType<PathTestResult> = [
    { title: 'حامل / هدف', dataIndex: 'target', key: 'target' },
    {
      title: 'قابل دسترسی',
      dataIndex: 'reachable',
      key: 'reachable',
      render: (v: boolean) => <Tag color={v ? 'success' : 'error'}>{v ? 'بله' : 'خیر'}</Tag>,
    },
    { title: 'حداقل تاخیر', dataIndex: 'min_ms', key: 'min', render: (v: number) => `${v.toFixed(1)} ms` },
    { title: 'میانگین', dataIndex: 'avg_ms', key: 'avg', render: (v: number) => `${v.toFixed(1)} ms` },
    { title: 'حداکثر', dataIndex: 'max_ms', key: 'max', render: (v: number) => `${v.toFixed(1)} ms` },
    { title: 'جیتر', dataIndex: 'jitter_ms', key: 'jitter', render: (v: number) => `${v.toFixed(1)} ms` },
    { title: 'ضایعات', dataIndex: 'loss_pct', key: 'loss', render: (v: number) => `${v.toFixed(2)}%` },
  ];

  const results = result?.results || [];
  const bestLatency = results.length ? results.reduce((min, r) => Math.min(min, r.min_ms), Infinity) : 0;
  const maxLatency = results.length ? results.reduce((max, r) => Math.max(max, r.max_ms), 0) : 0;
  const maxLoss = results.length ? results.reduce((max, r) => Math.max(max, r.loss_pct), 0) : 0;

  return (
    <div className={styles.pathTestPage}>
      <div className={styles.pageHeader}>
        <div>
          <h1>تست مسیر و بنچمارک</h1>
          <p style={{ color: '#8c8c8c', margin: '4px 0 0' }}>اندازه‌گیری تاخیر، ضایعات و ثبات برای انتخاب بهترین موتور و پوشش</p>
        </div>
        <Space>
          <Button icon={<ReloadOutlined />} onClick={() => setResult(null)} />
        </Space>
      </div>

      <Row gutter={[24, 24]}>
        <Col lg={6} className={styles.configPanel}>
          <Card title={<span><SearchOutlined /> تنظیمات تست</span>} className={styles.configCard}>
            <Form
              layout="vertical"
              initialValues={config}
              onValuesChange={(_, all) => setConfig(prev => ({ ...prev, ...all }))}
            >
              <Form.Item name="target_hub_ip" label="IP هاب (ایران)" rules={[{ required: true }]}>
                <Input placeholder="185.100.200.50" />
              </Form.Item>

              <Form.Item name="target_node_ip" label="IP نود (خارج)" rules={[{ required: true }]}>
                <Input placeholder="185.200.100.50" />
              </Form.Item>

              <Form.Item name="engines" label="موتورها">
                <Select mode="multiple" placeholder="انتخاب موتورها" style={{ width: '100%' }}>
                  {engines.map(e => <Select.Option key={e.value} value={e.value}>{e.label}</Select.Option>)}
                </Select>
              </Form.Item>

              <Form.Item name="covers" label="پوشش‌های GRE">
                <Select mode="multiple" placeholder="انتخاب پوشش‌ها" style={{ width: '100%' }}>
                  {covers.map(c => <Select.Option key={c.value} value={c.value}>{c.label}</Select.Option>)}
                </Select>
              </Form.Item>

              <Divider />

              <Form.Item name="duration_sec" label="مدت تست (ثانیه)">
                <InputNumber min={10} max={300} style={{ width: '100%' }} />
              </Form.Item>

              <Form.Item name="packet_size" label="اندازه پکت (بایت)">
                <InputNumber min={64} max={9000} style={{ width: '100%' }} />
              </Form.Item>

              <Form.Item name="interval_ms" label="فاصله پکت‌ها (میلی‌ثانیه)">
                <InputNumber min={10} max={1000} style={{ width: '100%' }} />
              </Form.Item>

              <Form.Item name="timeout_sec" label="تایم‌اوت (ثانیه)">
                <InputNumber min={5} max={60} style={{ width: '100%' }} />
              </Form.Item>

              <Form.Item name="concurrency" label="تست‌های موازی">
                <InputNumber min={1} max={16} style={{ width: '100%' }} />
              </Form.Item>

              <Space direction="vertical" size="middle" style={{ width: '100%', marginTop: 16 }}>
                <Button type="primary" block icon={<CaretRightOutlined />} loading={running} onClick={handleRunTest}>
                  {running ? 'در حال تست...' : 'شروع تست مسیر'}
                </Button>
              </Space>
            </Form>
          </Card>

          <Card title="تست سریع بین سرورها" style={{ marginTop: 16 }}>
            <Form layout="vertical">
              <Form.Item label="سرور هاب">
                <Select
                  placeholder="انتخاب سرور ایران"
                  style={{ width: '100%' }}
                  value={hubIP || undefined}
                  onChange={(v: string) => setHubIP(v)}
                >
                  {nodes.filter(n => n.enabled).map(n => (
                    <Select.Option key={n.id} value={n.public_ip}>{n.name} ({n.public_ip})</Select.Option>
                  ))}
                </Select>
              </Form.Item>
              <Form.Item label="سرور نود">
                <Select
                  placeholder="انتخاب سرور خارج"
                  style={{ width: '100%' }}
                  value={nodeIP || undefined}
                  onChange={(v: string) => setNodeIP(v)}
                >
                  {nodes.filter(n => n.enabled).map(n => (
                    <Select.Option key={n.id} value={n.public_ip}>{n.name} ({n.public_ip})</Select.Option>
                  ))}
                </Select>
              </Form.Item>
              <Button block icon={<CaretRightOutlined />} loading={running} disabled={!hubIP || !nodeIP} onClick={handleRunBetween}>
                تست سریع
              </Button>
            </Form>
          </Card>
        </Col>

        <Col lg={18} className={styles.resultsPanel}>
          {result ? (
            <>
              <Card title={<span><DashboardOutlined /> نتایج تست مسیر</span>} className={styles.resultCard}>
                <div className={styles.resultHeader}>
                  <Space>
                    <Tag color={result.recommend?.includes('recommended') ? 'success' : 'warning'}>
                      توصیه: {result.recommend || 'تست کامل نشده'}
                    </Tag>
                    <Tag color="blue">بهترین حامل: {result.best_carrier || 'نامشخص'}</Tag>
                  </Space>
                </div>

                <Divider />

                <Card title="خلاصه نتایج" className={styles.summaryCard}>
                  <Row gutter={[16, 16]}>
                    <Col xs={24} sm={12} lg={6}>
                      <Statistic title="بهترین تاخیر" value={Number.isFinite(bestLatency) ? bestLatency.toFixed(1) : '-'} suffix="ms" />
                    </Col>
                    <Col xs={24} sm={12} lg={6}>
                      <Statistic title="بیشترین تاخیر" value={maxLatency.toFixed(1)} suffix="ms" />
                    </Col>
                    <Col xs={24} sm={12} lg={6}>
                      <Statistic title="بیشترین ضایعات" value={maxLoss.toFixed(2)} suffix="%" />
                    </Col>
                    <Col xs={24} sm={12} lg={6}>
                      <Statistic title="تعداد تست‌ها" value={results.length} />
                    </Col>
                  </Row>
                </Card>

                <Divider />

                <Card title="جزئیات هر حامل" className={styles.detailCard}>
                  <Table
                    columns={detailColumns}
                    dataSource={results}
                    rowKey={(r) => `${r.target}-${r.tested_at}`}
                    pagination={false}
                    scroll={{ x: 800 }}
                  />
                </Card>
              </Card>

              {history.length > 0 && (
                <Card title="تاریخچه تست‌ها" style={{ marginTop: 16 }}>
                  <Table
                    rowKey={(r) => `${r.target_node_ip}-${r.tested_at}`}
                    columns={[
                      { title: 'زمان', dataIndex: 'tested_at', key: 'time', render: (v: string) => new Date(v).toLocaleString('fa-IR') },
                      { title: 'نود مقصد', dataIndex: 'target_node_ip', key: 'node' },
                      { title: 'بهترین حامل', dataIndex: 'best_carrier', key: 'best' },
                      { title: 'توصیه', dataIndex: 'recommend', key: 'recommend' },
                      { title: 'مدت', dataIndex: 'duration_sec', key: 'dur', render: (v: number) => `${v}s` },
                    ]}
                    dataSource={history}
                    pagination={{ pageSize: 10 }}
                  />
                </Card>
              )}
            </>
          ) : (
            <Card className={styles.emptyState}>
              <div style={{ textAlign: 'center', padding: 60 }}>
                <BarChartOutlined style={{ fontSize: 48, color: '#d9d9d9', marginBottom: 16 }} />
                <h3>هنوز تستی انجام نشده</h3>
                <p style={{ color: '#8c8c8c', margin: '8px 0 24px' }}>تنظیمات را پیکربندی کرده و «شروع تست مسیر» را بزنید</p>
                {!config.target_hub_ip && (
                  <Alert type="info" showIcon message="برای شروع، IP هاب و نود مقصد را وارد کنید" style={{ maxWidth: 420, margin: '0 auto' }} />
                )}
              </div>
            </Card>
          )}
        </Col>
      </Row>
    </div>
  );
};

export default PathTest;
