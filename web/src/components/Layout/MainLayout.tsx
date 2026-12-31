import React, { useState, useEffect } from 'react';
import { Layout, Menu, Avatar, Dropdown, Tooltip, Space, Button, notification } from 'antd';
import type { MenuProps } from 'antd';
import {
  DashboardOutlined,
  HddOutlined,
  LinkOutlined,
  ClusterOutlined,
  SettingOutlined,
  UserOutlined,
  LogoutOutlined,
  SearchOutlined,
  MenuUnfoldOutlined,
  MenuFoldOutlined,
  ReloadOutlined,
  QuestionCircleOutlined,
  CodeOutlined,
} from '@ant-design/icons';
import { useNavigate, useLocation, NavLink, Outlet } from 'react-router-dom';
import { useAuth } from '@hooks/useAuth';
import styles from './MainLayout.module.css';
import { wsClient } from '@services/api';

const { Header, Sider, Content } = Layout;

const menuItems = [
  { key: '/', label: 'داشبورد', icon: <DashboardOutlined /> },
  { key: '/nodes', label: 'سرورها', icon: <HddOutlined /> },
  { key: '/tunnels', label: 'تونل‌ها', icon: <LinkOutlined /> },
  { key: '/clusters', label: 'کلاسترها', icon: <ClusterOutlined /> },
  { key: '/path-test', label: 'تست مسیر', icon: <SearchOutlined /> },
  { key: '/xui', label: '۳x-ui', icon: <CodeOutlined /> },
  { key: '/customers', label: 'مشتریان', icon: <UserOutlined /> },
  { key: '/settings', label: 'تنظیمات', icon: <SettingOutlined /> },
];

const MainLayout: React.FC = () => {
  const [collapsed, setCollapsed] = useState(false);
  const { user, logout } = useAuth();
  const navigate = useNavigate();
  const location = useLocation();

  useEffect(() => {
    const handleTunnelStatus = (data: any) => {
      notification.info({
        message: 'تغییر وضعیت تونل',
        description: `تونل ${data.tunnel_name ?? ''}: ${data.status ?? ''}`,
        duration: 3,
      });
    };

    const handleNodeStatus = (data: any) => {
      notification.warning({
        message: 'تغییر وضعیت سرور',
        description: `سرور ${data.node_name ?? ''}: ${data.online ? 'آنلاین' : 'آفلاین'}`,
        duration: 5,
      });
    };

    const handleCarrierSwitch = (data: any) => {
      notification.info({
        message: 'تغییر حامل',
        description: `تونل ${data.tunnel_name ?? ''}: ${data.from ?? ''} → ${data.to ?? ''}`,
        duration: 3,
      });
    };

    wsClient.on('tunnel_status', handleTunnelStatus);
    wsClient.on('node_status', handleNodeStatus);
    wsClient.on('carrier_switch', handleCarrierSwitch);
    wsClient.on('autopilot_action', handleCarrierSwitch);
    wsClient.on('health_update', handleCarrierSwitch);

    wsClient.connect().catch(() => undefined);

    return () => {
      wsClient.off('tunnel_status', handleTunnelStatus);
      wsClient.off('node_status', handleNodeStatus);
      wsClient.off('carrier_switch', handleCarrierSwitch);
      wsClient.off('autopilot_action', handleCarrierSwitch);
      wsClient.off('health_update', handleCarrierSwitch);
      wsClient.disconnect();
    };
  }, []);

  const handleLogout = async () => {
    await logout();
  };

  const menuProps: MenuProps = {
    mode: 'inline',
    theme: 'dark',
    selectedKeys: [location.pathname],
    onClick: ({ key }) => navigate(key),
    inlineCollapsed: collapsed,
    items: menuItems.map(item => ({
      key: item.key,
      label: item.label,
      icon: item.icon,
    })),
  };

  const docsItems: MenuProps['items'] = [
    { label: 'ریفرش', key: 'refresh', icon: <ReloadOutlined />, onClick: () => window.location.reload() },
    { type: 'divider' },
    {
      label: 'مستندات',
      key: 'docs',
      icon: <QuestionCircleOutlined />,
      onClick: () => window.open('https://github.com/behnammasoomi/speedvpntunell', '_blank'),
    },
  ];

  const userMenuItems: MenuProps['items'] = [
    { label: 'پروفایل', key: 'profile', icon: <UserOutlined />, onClick: () => navigate('/profile') },
    { type: 'divider' },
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
        onCollapse={value => setCollapsed(value)}
      >
        <div className={styles.logo}>
          <h1>SpeedVPN</h1>
          {collapsed && <span className={styles.logoMini}>SV</span>}
        </div>
        <Menu {...menuProps} />
      </Sider>
      <Layout className={styles.layout}>
        <Header className={styles.header}>
          {collapsed &&
            menuItems.map(item => (
              <Tooltip key={item.key} title={item.label} placement="bottom">
                <NavLink to={item.key} className={styles.navIcon}>
                  {item.icon}
                </NavLink>
              </Tooltip>
            ))}
          <div className={styles.headerRight}>
            <Space>
              <Button type="text" icon={<ReloadOutlined />} onClick={() => window.location.reload()} />
              <Dropdown menu={{ items: docsItems }} trigger={['click']}>
                <Button type="text" icon={<QuestionCircleOutlined />} />
              </Dropdown>
              <Dropdown menu={{ items: userMenuItems }} trigger={['click']}>
                <Space>
                  <Avatar
                    size={32}
                    src={`https://ui-avatars.com/api/?name=${user?.username || 'Admin'}&background=1677ff&color=fff`}
                  />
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
