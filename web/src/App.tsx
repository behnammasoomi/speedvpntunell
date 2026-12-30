import React, { useEffect, useState } from 'react';
import { Routes, Route, Navigate, Outlet } from 'react-router-dom';
import { message, notification } from 'antd';
import { useAuth, useRequireAuth, useRedirectIfAuthenticated } from '@hooks/useAuth';
import MainLayout from '@components/Layout/MainLayout';
import Login from '@pages/Login';
import Dashboard from '@pages/Dashboard';
import Nodes from '@pages/Nodes';
import Tunnels from '@pages/Tunnels';
import Clusters from '@pages/Clusters';
import PathTest from '@pages/PathTest';
import Settings from '@pages/Settings';
import XUI from '@pages/XUI';
import Customers from '@pages/Customers';
import Profile from '@pages/Profile';
import NotFound from '@pages/NotFound';
import { wsClient } from '@services/api';
import styles from './App.module.css';

function PublicRoute({ children }: { children: React.ReactNode }) {
  const { loading, isAuthenticated } = useRedirectIfAuthenticated();
  
  if (loading) return null;
  if (isAuthenticated) return <Navigate to="/" replace />;
  return <>{children}</>;
}

function PrivateRoute({ children }: { children: React.ReactNode }) {
  const { loading, isAuthenticated } = useRequireAuth();
  
  if (loading) return null;
  if (!isAuthenticated) return null;
  return <>{children}</>;
}

function AppRoutes() {
  const { isAuthenticated } = useAuth();
  
  return (
    <Routes>
      <Route path="/login" element={<PublicRoute><Login /></PublicRoute>} />
      
      <Route element={<PrivateRoute><MainLayout /></PrivateRoute>}>
        <Route path="/" element={<Dashboard />} />
        <Route path="/nodes" element={<Nodes />} />
        <Route path="/nodes/new" element={<Nodes />} />
        <Route path="/tunnels" element={<Tunnels />} />
        <Route path="/tunnels/new" element={<Tunnels />} />
        <Route path="/clusters" element={<Clusters />} />
        <Route path="/path-test" element={<PathTest />} />
        <Route path="/settings" element={<Settings />} />
        <Route path="/xui" element={<XUI />} />
        <Route path="/customers" element={<Customers />} />
        <Route path="/profile" element={<Profile />} />
      </Route>
      
      <Route path="*" element={<NotFound />} />
    </Routes>
  );
}

const App: React.FC = () => {
  const [initialized, setInitialized] = useState(false);
  
  useEffect(() => {
    // Configure notification
    notification.config({
      placement: 'topRight',
      duration: 3,
      maxCount: 5,
      rtl: true,
    });
    
    // Configure message
    message.config({
      maxCount: 3,
      duration: 3,
      rtl: true,
    });
    
    // Initialize WebSocket after auth
    // wsClient.connect().catch(console.error);
    
    setInitialized(true);
  }, []);
  
  if (!initialized) {
    return (
      <div className={styles.loadingContainer}>
        <div className={styles.loadingSpinner} />
        <p className={styles.loadingText}>در حال بارگذاری...</p>
      </div>
    );
  }
  
  return <AppRoutes />;
};

export default App;