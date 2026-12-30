import React, { useEffect, useState } from 'react';
import { Row, Col, Card, Statistic, Trend, Grid, Tag, Space, Button, Dropdown, Menu, Spin, Alert, Skeleton } from 'antd';
import {
  ServerOutlined,
  LinkOutlined,
  ClusterOutlined,
  WarningOutlined,
  CheckCircleOutlined,
  CloseCircleOutlined,
  ReloadOutlined,
  PlusOutlined,
  SearchOutlined,
  SettingOutlined,
} from '@ant-design/icons';
import { useTranslation } from 'react-i18next';
import { useAllHealth, useTunnels, useNodes, useClusters } from '@hooks/useData';
import { formatNumber, formatBytes, formatDuration } from '@utils/format';
import styles from './Dashboard.module.css';

const { Item } = Menu;

const Dashboard: React.FC = () => {
  const { t } = useTranslation();
  const [refreshing, setRefreshing] = useState(false);
  
  const { health, loading: healthLoading, refetch: refetchHealth } = useAllHealth();
  const { tunnels, loading: tunnelsLoading, refetch: refetchTunnels } = useTunnels(false);
  const { nodes, loading: nodesLoading, refetch: refetchNodes } = useNodes(false);
  const { clusters, loading: clustersLoading, refetch: refetchClusters } = useClusters();

  const handleRefresh = async () => {
    setRefreshing(true);
    await Promise.all([refetchHealth(), refetchTunnels(), refetchNodes(), refetchClusters()]);
    setRefreshing(false);
  };

  // Calculate stats
  const stats = {
    totalTunnels: tunnels.length,
    runningTunnels: tunnels.filter(t => t.status === 'running').length,
    totalNodes: nodes.length,
    onlineNodes: nodes.filter(n => n.online).length,
    totalClusters: clusters.length,
    activeClusters: clusters.filter(c => c.enabled).length,
  };

  const healthStatus = health?.hub ? {
    cpu: health.hub.cpu_percent,
    memory: (health.hub.mem_used / health.hub.mem_total) * 100,
    disk: (health.hub.disk_used / health.hub.disk_total) * 100,
    load: health.hub.load1,
    uptime: health.hub.uptime_sec,
  } : null;

  if (healthLoading || tunnelsLoading || nodesLoading) {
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

  return (
    <div className={styles.dashboard}>
      {/* Header */}
      <div className={styles.header}>
        <div className={styles.headerLeft}>
          <h1 className={styles.title}>{t('dashboard')}</h1>
          <p className={styles.subtitle}>{t('dashboard_subtitle')}</p>
        </div>
        <div className={styles.headerRight}>
          <Button type="primary" icon={<PlusOutlined />} onClick={() => window.location.href = '/tunnels/new'}>
            {t('new_tunnel')}
          </Button>
          <Button icon={<ReloadOutlined />} loading={refreshing} onClick={handleRefresh}>
            {t('refresh')}
          </Button>
        </div>
      </div>

      {/* Stats Cards */}
      <Row gutter={[24, 24]} className={styles.statsRow}>
        <Col xs={24} sm={12} lg={6}>
          <Card className={styles.statCard}>
            <div className={styles.statHeader}>
              <span className={styles.statLabel}>{t('total_tunnels')}</span>
              <Tag color={stats.runningTunnels > 0 ? 'success' : 'default'}>
                {stats.runningTunnels}/{stats.totalTunnels}
              </Tag>
            </div>
            <Statistic
              value={stats.totalTunnels}
              prefix={<LinkOutlined className={styles.statIcon} />}
              valueStyle={{ fontSize: 32 }}
            />
          </Card>
        </Col>
        <Col xs={24} sm={12} lg={6}>
          <Card className={styles.statCard}>
            <div className={styles.statHeader}>
              <span className={styles.statLabel}>{t('running_tunnels')}</span>
              <Tag color={stats.runningTunnels > 0 ? 'success' : 'warning'}>
                {t('running')}
              </Tag>
            </div>
            <Statistic
              value={stats.runningTunnels}
              prefix={<CheckCircleOutlined className={styles.statIconSuccess} />}
              valueStyle={{ fontSize: 32 }}
            />
          </Card>
        </Col>
        <Col xs={24} sm={12} lg={6}>
          <Card className={styles.statCard}>
            <div className={styles.statHeader}>
              <span className={styles.statLabel}>{t('nodes')}</span>
              <Tag color={stats.onlineNodes > 0 ? 'success' : 'default'}>
                {stats.onlineNodes}/{stats.totalNodes}
              </Tag>
            </div>
            <Statistic
              value={stats.totalNodes}
              prefix={<ServerOutlined className={styles.statIcon} />}
              valueStyle={{ fontSize: 32 }}
            />
          </Card>
        </Col>
        <Col xs={24} sm={12} lg={6}>
          <Card className={styles.statCard}>
            <div className={styles.statHeader}>
              <span className={styles.statLabel}>{t('clusters')}</span>
              <Tag color={stats.activeClusters > 0 ? 'success' : 'default'}>
                {stats.activeClusters}/{stats.totalClusters}
              </Tag>
            </div>
            <Statistic
              value={stats.totalClusters}
              prefix={<ClusterOutlined className={styles.statIcon} />}
              valueStyle={{ fontSize: 32 }}
            />
          </Card>
        </Col>
      </Row>

      {/* Health Overview */}
      <Row gutter={[24, 24]} className={styles.healthRow}>
        <Col xs={24} lg={12}>
          <Card title={<span><WarningOutlined /> {t('hub_health')}</span> className={styles.healthCard}>
            {healthStatus ? (
              <Grid container gap={[16, 16]}>
                <Grid.Item xs={24} sm={12} lg={6}>
                  <Statistic
                    title={t('cpu_usage')}
                    value={healthStatus.cpu.toFixed(1)}
                    suffix="%"
                    precision={1}
                    valueStyle={{ color: healthStatus.cpu > 80 ? '#ff4d4f' : healthStatus.cpu > 60 ? '#faad14' : '#52c41a' }}
                  />
                </Grid.Item>
                <Grid.Item xs={24} sm={12} lg={6}>
                  <Statistic
                    title={t('memory_usage')}
                    value={healthStatus.memory.toFixed(1)}
                    suffix="%"
                    precision={1}
                    valueStyle={{ color: healthStatus.memory > 85 ? '#ff4d4f' : healthStatus.memory > 70 ? '#faad14' : '#52c41a' }}
                  />
                </Grid.Item>
                <Grid.Item xs={24} sm={12} lg={6}>
                  <Statistic
                    title={t('disk_usage')}
                    value={healthStatus.disk.toFixed(1)}
                    suffix="%"
                    precision={1}
                    valueStyle={{ color: healthStatus.disk > 90 ? '#ff4d4f' : healthStatus.disk > 75 ? '#faad14' : '#52c41a' }}
                  />
                </Grid.Item>
                <Grid.Item xs={24} sm={12} lg={6}>
                  <Statistic
                    title={t('load_average')}
                    value={healthStatus.load.toFixed(2)}
                    precision={2}
                  />
                </Grid.Item>
                <Grid.Item xs={24} sm={12} lg={6}>
                  <Statistic
                    title={t('uptime')}
                    value={formatDuration(healthStatus.uptime)}
                  />
                </Grid.Item>
                <Grid.Item xs={24} sm={12} lg={6}>
                  <Statistic
                    title={t('total_memory')}
                    value={formatBytes(health?.hub?.mem_total || 0)}
                  />
                </Grid.Item>
              </Grid>
            ) : (
              <Alert message={t('health_data_unavailable')} type="warning" />
            )}
        </Col>
        <Col xs={24} lg={12}>
          <Card title={<span>{t('quick_actions')}</span> className={styles.healthCard}>
            <Space direction="vertical" size="middle" style={{ width: '100%' }}>
              <Button block icon={<PlusOutlined />} onClick={() => window.location.href = '/tunnels/new'}>
                {t('create_new_tunnel')}
              </Button>
              <Button block icon={<ServerOutlined />} onClick={() => window.location.href = '/nodes/new'}>
                {t('add_new_node')}
              </Button>
              <Button block icon={<ClusterOutlined />} onClick={() => window.location.href = '/clusters/new'}>
                {t('create_cluster')}
              </Button>
              <Button block icon={<SearchOutlined />} onClick={() => window.location.href = '/path-test'}>
                {t('run_path_test')}
              </Button>
              <Button block icon={<SettingOutlined />} onClick={() => window.location.href = '/settings'}>
                {t('settings')}
              </Button>
            </Space>
          </Card>
        </Col>
      </Row>

      {/* Tunnel Status Overview */}
      <Row gutter={[24, 24]} className={styles.tunnelsRow}>
        <Col xs={24}>
          <Card title={<span>{t('tunnel_status_overview')}</span} className={styles.healthCard}>
            {tunnels.length === 0 ? (
              <div className={styles.emptyState}>
                <LinkOutlined style={{ fontSize: 48, color: '#d9d9d9', marginBottom: 16 }} />
                <p className={styles.emptyText}>{t('no_tunnels_yet')}</p>
                <Button type="primary" icon={<PlusOutlined />} onClick={() => window.location.href = '/tunnels/new'}>
                  {t('create_first_tunnel')}
                </Button>
              </div>
            ) : (
              <div className={styles.tunnelGrid}>
                {tunnels.slice(0, 12).map(tunnel => (
                  <Card key={tunnel.id} className={styles.tunnelCard} hoverable>
                    <div className={styles.tunnelCardHeader}>
                      <h4 className={styles.tunnelName}>{tunnel.name}</h4>
                      <Tag color={getStatusColor(tunnel.status)}>
                        {getStatusText(tunnel.status)}
                      </Tag>
                    </div>
                    <div className={styles.tunnelMeta}>
                      <div className={styles.metaItem}>
                        <span className={styles.metaLabel}>{t('engine')}</span>
                        <span className={styles.metaValue engineBadge(tunnel.engine)}>
                          {getEngineLabel(tunnel.engine)}
                        </span>
                      </div>
                      <div className={styles.metaItem}>
                        <span className={styles.metaLabel}>{t('port')}</span>
                        <span className={styles.metaValue}>{tunnel.public_port}</span>
                      </div>
                      <div className={styles.metaItem}>
                        <span className={styles.metaLabel}>{t('target')}</span>
                        <span className={styles.metaValue}>{tunnel.target_host}:{tunnel.target_port}</span>
                      </div>
                      {tunnel.latency_ms && (
                        <div className={styles.metaItem}>
                          <span className={styles.metaLabel}>{t('latency')}</span>
                          <span className={styles.metaValue}>{tunnel.latency_ms.toFixed(0)} ms</span>
                        </div>
                      )}
                    </div>
                    <div className={styles.tunnelActions}>
                      <Button type="link" size="small" onClick={() => window.location.href = `/tunnels/${tunnel.id}`}>
                        {t('details')}
                      </Button>
                      <Button 
                        type="link" 
                        size="small" 
                        danger={tunnel.status === 'running'}
                        onClick={() => tunnel.status === 'running' ? stopTunnel(tunnel.id) : startTunnel(tunnel.id)}
                      >
                        {tunnel.status === 'running' ? t('stop') : t('start')}
                      </Button>
                    </div>
                  </Card>
                ))}
              </div>
            )}
        </Col>
      </Row>

      {/* Node Status */}
      <Row gutter={[24, 24]} className={styles.nodesRow}>
        <Col xs={24}>
          <Card title={<span>{t('node_status')}</span} className={styles.healthCard}>
            {nodes.length === 0 ? (
              <div className={styles.emptyState}>
                <ServerOutlined style={{ fontSize: 48, color: '#d9d9d9', marginBottom: 16 }} />
                <p className={styles.emptyText}>{t('no_nodes_yet')}</p>
                <Button type="primary" icon={<PlusOutlined />} onClick={() => window.location.href = '/nodes/new'}>
                  {t('add_first_node')}
                </Button>
              </div>
            ) : (
              <div className={styles.nodeGrid}>
                {nodes.map(node => (
                  <Card key={node.id} className={styles.nodeCard} hoverable>
                    <div className={styles.nodeCardHeader}>
                      <h4 className={styles.nodeName}>{node.name}</h4>
                      <Tag color={node.online ? 'success' : 'error'}>
                        {node.online ? t('online') : t('offline')}
                      </Tag>
                    </div>
                    <div className={styles.nodeMeta}>
                      <div className={styles.metaItem}>
                        <span className={styles.metaLabel}>{t('ip')}</span>
                        <span className={styles.metaValue}>{node.public_ip}</span>
                      </div>
                      <div className={styles.metaItem}>
                        <span className={styles.metaLabel}>{t('latency')}</span>
                        <span className={styles.metaValue}>{node.latency_ms?.toFixed(0) || '-'} ms</span>
                      </div>
                      <div className={styles.metaItem}>
                        <span className={styles.metaLabel}>{t('region')}</span>
                        <span className={styles.metaValue}>{node.region || '-'}</span>
                      </div>
                      <div className={styles.metaItem}>
                        <span className={styles.metaLabel}>{t('provider')}</span>
                        <span className={styles.metaValue}>{node.provider || '-'}</span>
                      </div>
                      {node.metrics && (
                        <>
                          <div className={styles.metaItem}>
                            <span className={styles.metaLabel}>{t('cpu')}</span>
                            <span className={styles.metaValue}>{node.metrics.cpu_percent?.toFixed(1) || '-'}%</span>
                          </div>
                          <div className={styles.metaItem}>
                            <span className={styles.metaLabel}>{t('memory')}</span>
                            <span className={styles.metaValue}>{((node.metrics.mem_used / node.metrics.mem_total) * 100).toFixed(1)}%</span>
                          </div>
                        </>
                      )}
                    </div>
                  </Card>
                ))}
              </div>
            )}
        </Col>
      </Row>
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

function engineBadge(engine: string): string {
  return `engine-${engine}`;
}

function formatDuration(seconds: number): string {
  const days = Math.floor(seconds / 86400);
  const hours = Math.floor((seconds % 86400) / 3600);
  const minutes = Math.floor((seconds % 3600) / 60);
  if (days > 0) return `${days}د ${hours}س`;
  if (hours > 0) return `${hours}س ${minutes}د`;
  return `${minutes}د`;
}

function formatBytes(bytes: number): string {
  if (bytes === 0) return '0 B';
  const k = 1024;
  const sizes = ['B', 'KB', 'MB', 'GB', 'TB'];
  const i = Math.floor(Math.log(bytes) / Math.log(k));
  return parseFloat((bytes / Math.pow(k, i)).toFixed(2)) + ' ' + sizes[i];
}

async function startTunnel(id: string) {
  // Implementation would call API
}

async function stopTunnel(id: string) {
  // Implementation would call API
}

export default Dashboard;