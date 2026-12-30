import React, { useState, useEffect } from 'react';
import { Layout, Menu, Avatar, Dropdown, Badge, Tooltip, Space, Button, theme } from 'antd';
import {
  DashboardOutlined,
  ServerOutlined,
  LinkOutlined,
  ClusterOutlined,
  SettingOutlined,
  UserOutlined,
  LogoutOutlined,
  BellOutlined,
  SearchOutlined,
  MenuUnfoldOutlined,
  MenuFoldOutlined,
  ReloadOutlined,
  QuestionCircleOutlined,
  CodeOutlined,
} from '@ant-design/icons';
import { useNavigate, useLocation, NavLink, Outlet } from 'react-router-dom';
import { useAuth } from '@hooks/useAuth';
import { useTranslation } from 'react-i18next';
import styles from './MainLayout.module.css';
import { WSMessage, wsClient, type WSEventType } from '@services/api';
import { notification } from 'antd';

const { Header, Sider, Content } = Layout;
const { SubMenu } = Menu;

const menuItems = [
  { key: '/', label: 'داشبورد', icon: <DashboardOutlined /> },
  { key: '/nodes', label: 'سرورها', icon: <ServerOutlined /> },
  { key: '/tunnels', label: 'تونل‌ها', icon: <LinkOutlined /> },
  { key: '/clusters', label: 'کلاسترها', icon: <ClusterOutlined /> },
  { key: '/path-test', label: 'تست مسیر', icon: <SearchOutlined /> },
  { key: '/xui', label: '۳x-ui', icon: <CodeOutlined /> },
  { key: '/plans', label: 'پلن‌ها', icon: <ServerOutlined /> },
  { key: '/customers', label: 'مشتریان', icon: <UserOutlined /> },
  { key: '/settings', label: 'تنظیمات', icon: <SettingOutlined /> },
];

const MainLayout: React.FC = () => {
  const [collapsed, setCollapsed] = useState(false);
  const [notifications, setNotifications] = useState<Array<{id: string; type: string; title: string; time: string}>>([]);
  const { user, logout, isAuthenticated } = useAuth();
  const navigate = useNavigate();
  const location = useLocation();
  const { t } = useTranslation();

  useEffect(() => {
    // Setup WebSocket listeners
    const handleTunnelStatus = (data: any) => {
      notification.info({
        message: 'تغییر وضعیت تونل',
        description: `تونل ${data.tunnel_name}: ${data.status}`,
        duration: 3,
      });
    };

    const handleNodeStatus = (data: any) => {
      notification.warning({
        message: 'تغییر وضعیت سرور',
        description: `سرور ${data.node_name}: ${data.online ? 'آنلاین' : 'آفلاین'}`,
        duration: 5,
      });
    };

    const handleCarrierSwitch = (data: any) => {
      notification.info({
        message: 'تغییر حامل',
        description: `تونل ${data.tunnel_name}: ${data.from} → ${data.to}`,
        duration: 3,
      });
    };

    wsClient.on('tunnel_status', handleTunnelStatus);
    wsClient.on('node_status', handleNodeStatus);
    wsClient.on('carrier_switch', handleCarrierSwitch);
    wsClient.on('autopilot_action', handleCarrierSwitch);
    wsClient.on('health_update', handleCarrierSwitch);

    wsClient.connect().catch(console.error);

    return () => {
      wsClient.off('tunnel_status', handleTunnelStatus);
      wsClient.off('node_status', handleNodeStatus);
      wsClient.off('carrier_switch', handleCarrierSwitch);
      wsClient.off('autopilot_action', handleCarrierSwitch);
      wsClient.off('health_update', handleCarrierSwitch);
      wsClient.disconnect();
    };
  }, []);

  const handleMenuClick = (key: string) => {
    navigate(key);
  };

  const handleLogout = async () => {
    await logout();
  };

  const menuProps = {
    mode: 'inline' as const,
    theme: 'dark' as const,
    selectedKeys: [location.pathname],
    onClick: ({ key }: { key: string }) => handleMenuClick(key),
    inlineCollapsed: collapsed,
    items: menuItems.map(item => ({
      key: item.key,
      label: item.label,
      icon: item.icon,
    })),
  };

  const userMenuItems = [
    { label: 'پروفایل', key: 'profile', icon: <UserOutlined />, onClick: () => navigate('/profile') },
    { type: 'divider' as const },
    { label: 'خروج', key: 'logout', icon: <LogoutOutlined />, danger: true, onClick: handleLogout },
  ];

  return (
    <Layout style={{ minHeight: '100vh' }}>
      <Sider
        trigger={null}
        collapsible
        collapsed={collapsed}
        className="sider"
        breakpoint="lg"
        onBreakpoint={broken => setCollapsed(broken)}
        onCollapse={(collapsed) => setCollapsed(collapsed)}
      >
        <div className={styles.logo}>
          <h1>SpeedVPN</h1>
          {collapsed && <span className={styles.logoMini}>SV</span>}
        </div>
        <Menu {...menuProps} />
      </Sider>
      <Layout className={styles.layout}>
        <Header className={styles.header}>
          {React.Children.toArray(
            menuItems.map(item => (
              collapsed && (
                <Tooltip key={item.key} title={item.label} placement="bottom">
                  <NavLink to={item.key} className={styles.navIcon}>
                    {item.icon}
                  </NavLink>
                </Tooltip>
              )
            ))
          )}
          <div className={styles.headerRight}>
            <Space>
              <Button type="text" icon={<ReloadOutlined />} onClick={() => window.location.reload()} />
              <Dropdown overlay={({
                items: [
                  { label: 'ریفرش', key: 'refresh', icon: <ReloadOutlined />, onClick: () => window.location.reload() },
                  { type: 'divider' },
                  { label: 'مستندات', key: 'docs', icon: <QuestionCircleOutlined />, onClick: () => window.open('https://github.com/behnammasoomi/speedvpntunell', '_blank') },
                ]
              })} trigger={['click']}>
                <Button type="text" icon={<QuestionCircleOutlined />} />
              </Dropdown>
              <Dropdown overlay={({
                items: userMenuItems,
              })} trigger={['click']}>
                <Space>
                  <Avatar size={32} src={`https://ui-avatars.com/api/?name=${user?.username || 'Admin'}&background=1677ff&color=fff`} />
                  <span className={styles.username}>{user?.username}</span>
                </Space>
              </Dropdown>
            </Space>
          </div>
          <Button
            type="primary"
            size="small"
            icon={collapsed ? <MenuUnfoldOutlined /> : <MenuFoldOutlined />}
            onClick={() => setCollapsed(!collapsed)}
            className={styles.collapseBtn}
          />
        </Header>
        <Content className={styles.content}>
          <Outlet />
        </Content>
      </Layout>
    </Layout>
  );
};

export default MainLayout;