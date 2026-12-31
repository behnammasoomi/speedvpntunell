import React, { useState } from 'react';
import {
  Card, Form, Input, Button, Alert, Avatar,
  Divider, Tabs, message, Switch, Tag,
} from 'antd';
import {
  UserOutlined, LockOutlined,
  QrcodeOutlined, SaveOutlined, BellOutlined,
} from '@ant-design/icons';
import { useAuth } from '@hooks/useAuth';
import styles from './Profile.module.css';

const Profile: React.FC = () => {
  const { user, changePassword } = useAuth();
  const [passwordForm] = Form.useForm();
  const [loading, setLoading] = useState(false);

  const onPasswordSubmit = async (values: any) => {
    if (values.new_password !== values.confirm_password) {
      message.error('رمزهای جدید یکسان نیستند');
      return;
    }
    setLoading(true);
    try {
      const success = await changePassword(values.old_password, values.new_password);
      if (success) {
        passwordForm.resetFields();
      }
    } finally {
      setLoading(false);
    }
  };

  const tabs = [
    {
      key: 'profile',
      label: <span><UserOutlined /> پروفایل</span>,
      children: (
        <>
          <div className={styles.profileHeader}>
            <Avatar size={80} src={`https://ui-avatars.com/api/?name=${user?.username || 'Admin'}&background=1677ff&color=fff&size=128`} />
            <div style={{ marginTop: 16 }}>
              <h2>{user?.username}</h2>
              <Tag color="blue">{user?.role === 'admin' ? 'مدیر' : 'کاربر'}</Tag>
              {user?.totp_enabled && <Tag color="green">2FA فعال</Tag>}
            </div>
          </div>

          <Divider style={{ margin: '24px 0' }} />

          <Form layout="vertical" style={{ maxWidth: 400 }}>
            <Form.Item label="نام کاربری">
              <Input value={user?.username || ''} disabled />
            </Form.Item>

            <Form.Item label="نقش">
              <Input value={user?.role === 'admin' ? 'مدیر سیستم' : 'کاربر عادی'} disabled />
            </Form.Item>

            <Form.Item label="احراز هویت دو مرحله‌ای">
              <Switch checkedChildren="فعال" unCheckedChildren="غیرفعال" checked={!!user?.totp_enabled} disabled />
            </Form.Item>

            <Divider style={{ margin: '16px 0' }} />

            <Button type="primary" icon={<QrcodeOutlined />} onClick={() => { /* setup 2FA from security settings */ }}>
              {user?.totp_enabled ? 'مشاهده QR Code' : 'تنظیم 2FA'}
            </Button>
          </Form>
        </>
      ),
    },
    {
      key: 'security',
      label: <span><LockOutlined /> امنیت</span>,
      children: (
        <>
          <Form form={passwordForm} layout="vertical" onFinish={onPasswordSubmit} style={{ maxWidth: 400 }}>
            <Alert message="تغییر رمز عبور" type="info" description="رمز عبور جدید باید حداقل ۱۰ کاراکتر باشد" style={{ marginBottom: 16 }} />

            <Form.Item name="old_password" label="رمز فعلی" rules={[{ required: true }]}>
              <Input.Password />
            </Form.Item>

            <Form.Item name="new_password" label="رمز جدید" rules={[{ required: true, min: 10 }]}>
              <Input.Password />
            </Form.Item>

            <Form.Item
              name="confirm_password"
              label="تایید رمز جدید"
              dependencies={['new_password']}
              rules={[
                { required: true },
                ({ getFieldValue }) => ({
                  validator: (_, value) =>
                    !value || getFieldValue('new_password') === value
                      ? Promise.resolve()
                      : Promise.reject(new Error('رمزها یکسان نیستند')),
                }),
              ]}
            >
              <Input.Password />
            </Form.Item>

            <Button type="primary" htmlType="submit" icon={<SaveOutlined />} loading={loading}>
              تغییر رمز عبور
            </Button>
          </Form>

          <Divider style={{ margin: '24px 0' }} />

          <Alert message="جلسات فعال" type="info" description="مدیریت دستگاه‌های وارد شده" style={{ marginBottom: 16 }} />
          <Button danger onClick={() => { /* logout all sessions */ }}>خروج از تمام دستگاه‌ها</Button>
        </>
      ),
    },
    {
      key: 'notifications',
      label: <span><BellOutlined /> اعلانات</span>,
      children: (
        <Card title="تنظیمات اعلان">
          <Form layout="vertical" style={{ maxWidth: 400 }}>
            <Form.Item name="email_alerts" valuePropName="checked">
              <Switch checkedChildren="ایمیل" unCheckedChildren="غیرفعال" />
            </Form.Item>
            <Form.Item name="telegram_alerts" valuePropName="checked">
              <Switch checkedChildren="تلگرام" unCheckedChildren="غیرفعال" />
            </Form.Item>
            <Form.Item name="webhook_alerts" valuePropName="checked">
              <Switch checkedChildren="وب‌هوک" unCheckedChildren="غیرفعال" />
            </Form.Item>
          </Form>
        </Card>
      ),
    },
  ];

  return (
    <div className={styles.profilePage}>
      <div className={styles.pageHeader}>
        <h1>پروفایل کاربری</h1>
        <p style={{ color: '#8c8c8c', margin: '4px 0 0' }}>مدیریت اطلاعات حساب کاربری و امنیت</p>
      </div>

      <Card className={styles.profileCard}>
        <Tabs defaultActiveKey="profile" items={tabs} />
      </Card>
    </div>
  );
};

export default Profile;
