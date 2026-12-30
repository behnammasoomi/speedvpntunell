import React, { useState } from 'react';
import { Form, Input, Button, Card, Alert, message, Checkbox } from 'antd';
import { LockOutlined, UserOutlined, LoadingOutlined, EyeOutlined, EyeInvisibleOutlined } from '@ant-design/icons';
import { useNavigate, useLocation } from 'react-router-dom';
import { useAuth } from '@hooks/useAuth';
import { useTranslation } from 'react-i18next';
import styles from './Login.module.css';

const Login: React.FC = () => {
  const [form] = Form.useForm();
  const [passwordVisible, setPasswordVisible] = useState(false);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  const [totpRequired, setTotpRequired] = useState(false);
  
  const { login } = useAuth();
  const navigate = useNavigate();
  const location = useLocation();
  const { t } = useTranslation();
  
  const from = location.state?.from?.pathname || '/';

  const onFinish = async (values: any) => {
    setLoading(true);
    setError('');
    
    try {
      const success = await login({
        username: values.username,
        password: values.password,
        totp: values.totp,
      });
      
      if (success) {
        // Login successful, navigate to intended page
        navigate(from, { replace: true });
      }
    } catch (e: any) {
      if (e.response?.data?.message?.includes('TOTP') || e.message?.includes('TOTP')) {
        setTotpRequired(true);
      } else {
        setError(e.response?.data?.message || e.message || 'خطا در ورود');
      }
    } finally {
      setLoading(false);
    }
  };

  const togglePasswordVisibility = () => {
    setPasswordVisible(!passwordVisible);
  };

  return (
    <div className={styles.loginContainer}>
      <div className={styles.loginCard}>
        <div className={styles.logo}>
          <h1>SpeedVPN</h1>
          <p>پنل مدیریت تونل</p>
        </div>
        
        <Card className={styles.formCard}>
          <Form form={form} name="login" onFinish={onFinish} className={styles.form}>
            {error && (
              <Alert
                message="خطای ورود"
                description={error}
                type="error"
                closable
                onClose={() => setError('')}
                style={{ marginBottom: 16 }}
              />
            )}
            
            <Form.Item
              name="username"
              label="نام کاربری"
              rules={[{ required: true, message: 'لطفاً نام کاربری را وارد کنید' }]}
            >
              <Input
                prefix={<UserOutlined className={styles.inputIcon} />}
                placeholder="نام کاربری"
                autoComplete="username"
                autoFocus
              />
            </Form.Item>
            
            <Form.Item
              name="password"
              label="رمز عبور"
              rules={[{ required: true, message: 'لطفاً رمز عبور را وارد کنید' }]}
            >
              <Input.Password
                prefix={<LockOutlined className={styles.inputIcon} />}
                placeholder="رمز عبور"
                type={passwordVisible ? 'text' : 'password'}
                suffix={
                  <span className={styles.passwordToggle} onClick={togglePasswordVisibility}>
                    {passwordVisible ? <EyeInvisibleOutlined /> : <EyeOutlined />}
                  </span>
                }
                autoComplete="current-password"
              />
            </Form.Item>
            
            {totpRequired && (
              <Form.Item
                name="totp"
                label="کد TOTP"
                rules={[{ required: true, message: 'لطفاً کد یکبار مصرف را وارد کنید' }]}
              >
                <Input placeholder="کد ۶ رقمی" maxLength={6} style={{ width: 120 }} />
              </Form.Item>
            )}
            
            <Form.Item>
              <Button
                type="primary"
                htmlType="submit"
                className={styles.submitBtn}
                loading={loading}
                block
                size="large"
                icon={loading ? <LoadingOutlined /> : null}
              >
                ورود
              </Button>
            </Form.Item>
            
            <div className={styles.footer}>
              <p>نسخه 0.1.7-dev</p>
            </div>
          </Form>
        </Card>
      </div>
    </div>
  );
};

export default Login;