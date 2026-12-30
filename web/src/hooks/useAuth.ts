import { useState, useEffect, useCallback } from 'react';
import { useNavigate, useLocation } from 'react-router-dom';
import { message } from 'antd';
import { authApi, type LoginRequest, type LoginResponse } from '@services/api';

interface User {
  username: string;
  role: string;
  totp_enabled: boolean;
}

export const useAuth = () => {
  const [user, setUser] = useState<User | null>(null);
  const [loading, setLoading] = useState(true);
  const [token, setToken] = useState<string | null>(() => localStorage.getItem('auth_token'));
  const navigate = useNavigate();
  const location = useLocation();

  const fetchUser = useCallback(async () => {
    if (!token) {
      setUser(null);
      setLoading(false);
      return;
    }

    try {
      const response = await authApi.me();
      if (response.data.success && response.data.data) {
        setUser(response.data.data);
      } else {
        throw new Error('Invalid response');
      }
    } catch (error) {
      console.error('Auth check failed:', error);
      localStorage.removeItem('auth_token');
      setToken(null);
      setUser(null);
    } finally {
      setLoading(false);
    }
  }, [token]);

  useEffect(() => {
    fetchUser();
  }, [fetchUser]);

  const login = async (credentials: LoginRequest) => {
    try {
      const response = await authApi.login(credentials);
      if (response.data.success && response.data.data) {
        const { token: newToken, user: userData } = response.data.data;
        localStorage.setItem('auth_token', newToken);
        setToken(newToken);
        setUser(userData);
        message.success('ورود موفقیت‌آمیز');
        
        // Redirect to intended page or dashboard
        const from = location.state?.from?.pathname || '/';
        navigate(from, { replace: true });
        return true;
      } else {
        throw new Error(response.data.message || 'ورود ناموفق');
      }
    } catch (error: any) {
      message.error(error.response?.data?.message || error.message || 'خطا در ورود');
      return false;
    }
  };

  const logout = async () => {
    try {
      await authApi.logout();
    } catch (e) {
      console.error('Logout error:', e);
    } finally {
      localStorage.removeItem('auth_token');
      setToken(null);
      setUser(null);
      navigate('/login', { replace: true });
    }
  };

  const changePassword = async (oldPassword: string, newPassword: string) => {
    try {
      const response = await authApi.changePassword(oldPassword, newPassword);
      if (response.data.success) {
        message.success('رمز عبور تغییر یافت');
        return true;
      }
      throw new Error(response.data.message);
    } catch (error: any) {
      message.error(error.response?.data?.message || error.message);
      return false;
    }
  };

  return {
    user,
    token,
    loading,
    login,
    logout,
    changePassword,
    isAuthenticated: !!user,
    isAdmin: user?.role === 'admin',
  };
};

// Hook for protecting routes
export const useRequireAuth = () => {
  const { loading, isAuthenticated } = useAuth();
  const navigate = useNavigate();
  const location = useLocation();

  useEffect(() => {
    if (!loading && !isAuthenticated) {
      navigate('/login', { 
        replace: true, 
        state: { from: location } 
      });
    }
  }, [loading, isAuthenticated, navigate, location]);

  return { loading, isAuthenticated };
};

// Hook for redirecting authenticated users away from login
export const useRedirectIfAuthenticated = () => {
  const { loading, isAuthenticated } = useAuth();
  const navigate = useNavigate();

  useEffect(() => {
    if (!loading && isAuthenticated) {
      navigate('/', { replace: true });
    }
  }, [loading, isAuthenticated, navigate]);

  return { loading, isAuthenticated };
};