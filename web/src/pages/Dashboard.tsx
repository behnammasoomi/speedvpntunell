import React, { useState } from 'react';
import { Row, Col, Card, Statistic, Tag, Button, Alert, Skeleton, Space } from 'antd';
import {
  HddOutlined, LinkOutlined, ClusterOutlined, WarningOutlined,
  CheckCircleOutlined, ReloadOutlined, PlusOutlined, SearchOutlined,
  SettingOutlined, PlayCircleOutlined, PauseCircleOutlined,
} from '@ant-design/icons';
import { useNavigate } from 'react-router-dom';
import { useAllHealth, useTunnels, useNodes, useClusters, useStartTunnel, useStopTunnel } from '@hooks/useData';
import { formatBytes, formatDuration, formatNumber } from '@utils/format';
import styles from './Dashboard.module.css';

const Dashboard: React.FC = () => {
  const navigate = useNavigate();
  const [refreshing, setRefreshing] = useState(false);

  const { health, loading: healthLoading, refetch: refetchHealth } = useAllHealth();
  const { tunnels, loading: tunnelsLoading, refetch: refetchTunnels } = useTunnels(true);
  const { nodes, loading: nodesLoading, refetch: refetchNodes } = useNodes(true);
  const { clusters, loading: clustersLoading, refetch: refetchClusters } = useClusters();
  const { execute: startTunnel } = useStartTunnel();
  const { execute: stopTunnel } = useStopTunnel();

  const handleRefresh = async () => {
    setRefreshing(true);
    try {
      await Promise.all([
        Promise.resolve(refetchHealth()),
        Promise.resolve(refetchTunnels()),
        Promise.resolve(refetchNodes()),
        Promise.resolve(refetchClusters()),
      ]);
    } finally {
      setRefreshing(false);
    }
  };

  const stats = {
    totalTunnels: tunnels.length,
    runningTunnels: tunnels.filter(t => t.status === 'running').length,
    totalNodes: nodes.length,
    onlineNodes: nodes.filter(n => n.online).length,
    totalClusters: clusters.length,
    activeClusters: clusters.filter(c => c.enabled).length,
  };

  const hub = health?.hub;

  if (healthLoading && tunnelsLoading && nodesLoading && clustersLoading) {
    return (
      <div className={styles.dashboard}>
        <Row gutter={24}>
          <Col xs={24} sm={12} lg={6}><Skeleton active /></Col>
          <Col xs={24} sm={12} lg={6}><Skeleton active /></Col>
          <Col xs={24} sm={12} lg={6}><Skeleton active /></Col>
          <Col xs={24} sm={12} lg={6}><Skeleton active /></Col>
        </Row>
      </div>
    );
  }

  const memPct = hub && hub.mem_total > 0 ? (hub.mem_used / hub.mem_total) * 100 : 0;
  const diskPct = hub && hub.disk_total > 0 ? (hub.disk_used / hub.disk_total) * 100 : 0;

  const onToggleTunnel = async (id: string, status: string) => {
    try {
      if (status === 'running') await stopTunnel(id);
      else await startTunnel(id);
      refetchTunnels();
    } catch {
      // handled by hook
    }
  };

  return (
    <div className={styles.dashboard}>
      <div className={styles.header}>
        <div className={styles.headerLeft}>
          <h1 className={styles.title}>داشبورد</h1>
          <p className={styles.subtitle}>نمای کلی وضعیت تونل‌ها، سرورها و کلاسترها</p>
        </div>
        <div className={styles.headerRight}>
          <Space>
            <Button type="primary" icon={<PlusOutlined />} onClick={() => navigate('/tunnels/new')}>
              تونل جدید
            </Button>
            <Button icon={<ReloadOutlined />} loading={refreshing} onClick={handleRefresh}>
              بروزرسانی
            </Button>
          </Space>
        </div>
      </div>

      <Row gutter={[24, 24]} className={styles.statsRow}>
        <Col xs={24} sm={12} lg={6}>
          <Card className={styles.statCard}>
            <div className={styles.statHeader}>
              <span className={styles.statLabel}>کل تونل‌ها</span>
              <Tag color={stats.runningTunnels > 0 ? 'success' : 'default'}>
                {formatNumber(stats.runningTunnels)}/{formatNumber(stats.totalTunnels)}
              </Tag>
            </div>
            <Statistic value={stats.totalTunnels} prefix={<LinkOutlined className={styles.statIcon} />} valueStyle={{ fontSize: 32 }} />
          </Card>
        </Col>
        <Col xs={24} sm={12} lg={6}>
          <Card className={styles.statCard}>
            <div className={styles.statHeader}>
              <span className={styles.statLabel}>تونل‌های فعال</span>
              <Tag color={stats.runningTunnels > 0 ? 'success' : 'warning'}>در حال اجرا</Tag>
            </div>
            <Statistic value={stats.runningTunnels} prefix={<CheckCircleOutlined className={styles.statIconSuccess} />} valueStyle={{ fontSize: 32 }} />
          </Card>
        </Col>
        <Col xs={24} sm={12} lg={6}>
          <Card className={styles.statCard}>
            <div className={styles.statHeader}>
              <span className={styles.statLabel}>سرورها</span>
              <Tag color={stats.onlineNodes > 0 ? 'success' : 'default'}>
                {formatNumber(stats.onlineNodes)}/{formatNumber(stats.totalNodes)}
              </Tag>
            </div>
            <Statistic value={stats.totalNodes} prefix={<HddOutlined className={styles.statIcon} />} valueStyle={{ fontSize: 32 }} />
          </Card>
        </Col>
        <Col xs={24} sm={12} lg={6}>
          <Card className={styles.statCard}>
            <div className={styles.statHeader}>
              <span className={styles.statLabel}>کلاسترها</span>
              <Tag color={stats.activeClusters > 0 ? 'success' : 'default'}>
                {formatNumber(stats.activeClusters)}/{formatNumber(stats.totalClusters)}
              </Tag>
            </div>
            <Statistic value={stats.totalClusters} prefix={<ClusterOutlined className={styles.statIcon} />} valueStyle={{ fontSize: 32 }} />
          </Card>
        </Col>
      </Row>

      <Row gutter={[24, 24]} className={styles.healthRow}>
        <Col xs={24} lg={12}>
          <Card
            className={styles.healthCard}
            title={<span><WarningOutlined /> سلامت سرور هاب</span>}
          >
            {hub ? (
              <Row gutter={[16, 16]}>
                <Col xs={12} sm={8}>
                  <Statistic
                    title="مصرف CPU"
                    value={hub.cpu_percent}
                    suffix="%"
                    precision={1}
                    valueStyle={{ color: hub.cpu_percent > 80 ? '#ff4d4f' : hub.cpu_percent > 60 ? '#faad14' : '#52c41a' }}
                  />
                </Col>
                <Col xs={12} sm={8}>
                  <Statistic
                    title="مصرف حافظه"
                    value={memPct}
                    suffix="%"
                    precision={1}
                    valueStyle={{ color: memPct > 85 ? '#ff4d4f' : memPct > 70 ? '#faad14' : '#52c41a' }}
                  />
                </Col>
                <Col xs={12} sm={8}>
                  <Statistic
                    title="مصرف دیسک"
                    value={diskPct}
                    suffix="%"
                    precision={1}
                    valueStyle={{ color: diskPct > 90 ? '#ff4d4f' : diskPct > 75 ? '#faad14' : '#52c41a' }}
                  />
                </Col>
                <Col xs={12} sm={8}>
                  <Statistic title="میانگین بار" value={hub.load1} precision={2} />
                </Col>
                <Col xs={12} sm={8}>
                  <Statistic title="مدت روشن بودن" value={formatDuration(hub.uptime_sec)} />
                </Col>
                <Col xs={12} sm={8}>
                  <Statistic title="حافظه کل" value={formatBytes(hub.mem_total)} />
                </Col>
              </Row>
            ) : (
              <Alert message="اطلاعات سلامت در دسترس نیست" type="warning" />
            )}
          </Card>
        </Col>
        <Col xs={24} lg={12}>
          <Card className={styles.healthCard} title="عملیات سریع">
            <Space direction="vertical" size="middle" style={{ width: '100%' }}>
              <Button block icon={<PlusOutlined />} onClick={() => navigate('/tunnels/new')}>ساخت تونل جدید</Button>
              <Button block icon={<HddOutlined />} onClick={() => navigate('/nodes/new')}>افزودن سرور جدید</Button>
              <Button block icon={<ClusterOutlined />} onClick={() => navigate('/clusters')}>مدیریت کلاسترها</Button>
              <Button block icon={<SearchOutlined />} onClick={() => navigate('/path-test')}>تست مسیر</Button>
              <Button block icon={<SettingOutlined />} onClick={() => navigate('/settings')}>تنظیمات</Button>
            </Space>
          </Card>
        </Col>
      </Row>

      <Row gutter={[24, 24]} className={styles.tunnelsRow}>
        <Col xs={24}>
          <Card className={styles.healthCard} title="وضعیت تونل‌ها">
            {tunnels.length === 0 ? (
              <div className={styles.emptyState}>
                <LinkOutlined style={{ fontSize: 48, color: '#d9d9d9', marginBottom: 16 }} />
                <p className={styles.emptyText}>هنوز تونلی ثبت نشده است</p>
                <Button type="primary" icon={<PlusOutlined />} onClick={() => navigate('/tunnels/new')}>
                  ساخت اولین تونل
                </Button>
              </div>
            ) : (
              <div className={styles.tunnelGrid}>
                {tunnels.slice(0, 12).map(tunnel => (
                  <Card key={tunnel.id} className={styles.tunnelCard} hoverable>
                    <div className={styles.tunnelCardHeader}>
                      <h4 className={styles.tunnelName}>{tunnel.name}</h4>
                      <Tag color={getStatusColor(tunnel.status)}>{getStatusText(tunnel.status)}</Tag>
                    </div>
                    <div className={styles.tunnelMeta}>
                      <div className={styles.metaItem}>
                        <span className={styles.metaLabel}>موتور</span>
                        <Tag color={getEngineColor(tunnel.engine)}>{getEngineLabel(tunnel.engine)}</Tag>
                      </div>
                      <div className={styles.metaItem}>
                        <span className={styles.metaLabel}>پورت</span>
                        <span className={styles.metaValue}>{tunnel.public_port}</span>
                      </div>
                      <div className={styles.metaItem}>
                        <span className={styles.metaLabel}>مقصد</span>
                        <span className={styles.metaValue}>{tunnel.target_host}:{tunnel.target_port}</span>
                      </div>
                      {tunnel.latency_ms ? (
                        <div className={styles.metaItem}>
                          <span className={styles.metaLabel}>تاخیر</span>
                          <span className={styles.metaValue}>{tunnel.latency_ms.toFixed(0)} ms</span>
                        </div>
                      ) : null}
                    </div>
                    <div className={styles.tunnelActions}>
                      <Button type="link" size="small" icon={<SearchOutlined />} onClick={() => navigate('/tunnels')}>
                        جزئیات
                      </Button>
                      <Button
                        type="link"
                        size="small"
                        danger={tunnel.status === 'running'}
                        icon={tunnel.status === 'running' ? <PauseCircleOutlined /> : <PlayCircleOutlined />}
                        onClick={() => onToggleTunnel(tunnel.id, tunnel.status)}
                      >
                        {tunnel.status === 'running' ? 'توقف' : 'شروع'}
                      </Button>
                    </div>
                  </Card>
                ))}
              </div>
            )}
          </Card>
        </Col>
      </Row>

      <Row gutter={[24, 24]} className={styles.nodesRow}>
        <Col xs={24}>
          <Card className={styles.healthCard} title="وضعیت سرورها">
            {nodes.length === 0 ? (
              <div className={styles.emptyState}>
                <HddOutlined style={{ fontSize: 48, color: '#d9d9d9', marginBottom: 16 }} />
                <p className={styles.emptyText}>هنوز سروری ثبت نشده است</p>
                <Button type="primary" icon={<PlusOutlined />} onClick={() => navigate('/nodes/new')}>
                  افزودن اولین سرور
                </Button>
              </div>
            ) : (
              <div className={styles.nodeGrid}>
                {nodes.map(node => (
                  <Card key={node.id} className={styles.nodeCard} hoverable>
                    <div className={styles.nodeCardHeader}>
                      <h4 className={styles.nodeName}>{node.name}</h4>
                      <Tag color={node.online ? 'success' : 'error'}>{node.online ? 'آنلاین' : 'آفلاین'}</Tag>
                    </div>
                    <div className={styles.nodeMeta}>
                      <div className={styles.metaItem}>
                        <span className={styles.metaLabel}>آی‌پی</span>
                        <span className={styles.metaValue}>{node.public_ip}</span>
                      </div>
                      <div className={styles.metaItem}>
                        <span className={styles.metaLabel}>تاخیر</span>
                        <span className={styles.metaValue}>{node.latency_ms ? `${node.latency_ms.toFixed(0)} ms` : '-'}</span>
                      </div>
                      <div className={styles.metaItem}>
                        <span className={styles.metaLabel}>منطقه</span>
                        <span className={styles.metaValue}>{node.region || '-'}</span>
                      </div>
                      <div className={styles.metaItem}>
                        <span className={styles.metaLabel}>ارائه‌دهنده</span>
                        <span className={styles.metaValue}>{node.provider || '-'}</span>
                      </div>
                      {node.metrics && (
                        <>
                          <div className={styles.metaItem}>
                            <span className={styles.metaLabel}>CPU</span>
                            <span className={styles.metaValue}>{(node.metrics.cpu_percent ?? 0).toFixed(1)}%</span>
                          </div>
                          <div className={styles.metaItem}>
                            <span className={styles.metaLabel}>حافظه</span>
                            <span className={styles.metaValue}>
                              {node.metrics.mem_total > 0
                                ? `${((node.metrics.mem_used / node.metrics.mem_total) * 100).toFixed(1)}%`
                                : '-'}
                            </span>
                          </div>
                        </>
                      )}
                    </div>
                  </Card>
                ))}
              </div>
            )}
          </Card>
        </Col>
      </Row>
    </div>
  );
};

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

export default Dashboard;
