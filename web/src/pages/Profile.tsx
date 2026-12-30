import React, { useState } from 'react';
import { 
  Card, Form, Input, Button, Alert, Avatar, 
  Space, Divider, Tabs, TabPane, message, Switch
} from 'antd';
import { 
  UserOutlined, LockOutlined, MobileOutlined, 
  QrcodeOutlined, SaveOutlined, EditOutlined
} from '@ant-design/icons';
import { useTranslation } from 'react-i18next';
import { useAuth } from '@hooks/useAuth';
import styles from './Profile.module.css';

const Profile: React.FC = () => {
  const { t } = useTranslation();
  const { user, changePassword } = useAuth();
  const [form] = Form.useForm();
  const [passwordVisible, setPasswordVisible] = useState(false);
  const [loading, setLoading] = useState(false);
  const [activeTab, setActiveTab] = useState('profile');

  const onPasswordSubmit = async (values: any) => {
    setLoading(true);
    try {
      const success = await changePassword(values.old_password, values.new_password);
      if (success) {
        message.success('رمز عبور با موفقیت تغییر یافت');
        form.resetFields();
      }
    } catch (e: any) {
      message.error(e.message || 'خطا در تغییر رمز عبور');
    } finally {
      setLoading(false);
    }
  };

  return (
    <div className={styles.profilePage}>
      <div className={styles.pageHeader}>
        <h1>پروفایل کاربری</h1>
        <p style={{ color: '#8c8c8c', margin: '4px 0 0' }}>مدیریت اطلاعات حساب کاربری و امنیت</p>
      </div>

      <Card className={styles.profileCard}>
        <Tabs activeKey={activeTab} onChange={setActiveTab}>
          <TabPane tab="اطلاعات کاربری" key="profile" tab={<><UserOutlined /> پروفایل</>}>
            <div className={styles.profileHeader}>
              <Avatar size={80} src={`https://ui-avatars.com/api/?name=${user?.username || 'Admin'}&background=1677ff&color=fff&size=128`} />
              <div style={{ marginTop: 16 }}>
                <h2>{user?.username}</h2>
                <Tag color="blue">{user?.role === 'admin' ? 'مدیر' : 'کاربر'}</Tag>
                {user?.totp_enabled && <Tag color="green">2FA فعال</Tag>}
              </div>
            </div>
            
            <Divider style={{ margin: '24px 0' }} />
            
            <Form form={form} layout="vertical" style={{ maxWidth: 400 }}>
              <Form.Item name="username" label="نام کاربری">
                <Input value={user?.username} disabled />
              </Form.Item>
              
              <Form.Item name="role" label="نقش">
                <Input value={user?.role === 'admin' ? 'مدیر سیستم' : 'کاربر عادی'} disabled />
              </Form.Item>
              
              <Form.Item name="totp" label="احراز هویت دو مرحله‌ای" valuePropName="checked">
                <Switch checkedChildren="فعال" unCheckedChildren="غیرفعال" checked={user?.totp_enabled} disabled />
              </Form.Item>
              
              <Divider style={{ margin: '16px 0' }} />
              
              <Button type="primary" icon={<QrcodeOutlined />} onClick={() => { /* setup 2FA */ }}>
                {user?.totp_enabled ? 'مشاهده QR Code' : 'تنظیم 2FA'}
              </Button>
            </Form>
          </TabPane>

          <TabPane tab="امنیت" key="security" tab={<><LockOutlined /> امنیت</>}>
            <Form form={form} layout="vertical" onFinish={form.validateFields().then(values => {
              changePassword(values.old_password, values.new_password).then(() => {
                message.success('رمز عبور تغییر یافت');
                form.resetFields();
              }).catch((e: any) => message.error(e.message));
            }).catch(() => {})} style={{ maxWidth: 400 }}>
              <Alert message="تغییر رمز عبور" type="info" description="رمز عبور جدید باید حداقل ۱۰ کاراکتر باشد" style={{ marginBottom: 16 }} />
              
              <Form.Item name="old_password" label="رمز فعلی" rules={[{ required: true }]}>
                <Input.Password />
              </Form.Item>
              
              <Form.Item name="new_password" label="رمز جدید" rules={[{ required: true, min: 10 }]}>
                <Input.Password />
              </Form.Item>
              
              <Form.Item name="confirm_password" label="تایید رمز جدید" rules={[{ required: true }, ({ getFieldValue }) => ({ validator: (_, value) => getFieldValue('new_password') === value ? Promise.resolve() : Promise.reject(new Error('رمزها совпадают')) })]}>
                <Input.Password />
              </Form.Item>
              
              <Button type="primary" htmlType="submit" icon={<SaveOutlined />} loading={loading}>
                تغییر رمز عبور
              </Button>
            </Form>
            
            <Divider style={{ margin: '24px 0' }} />
            
            <Alert message="جلسات فعال" type="info" description="مدیریت دستگاه‌های وارد شده" style={{ marginBottom: 16 }} />
            <Button danger onClick={() => { /* logout all */ }}>خروج از تمام دستگاه‌ها</Button>
          </TabPane>

          <TabPane tab="اعلانات" key="notifications" tab={<><BellOutlined /> اعلانات</>}>
            <Card title="تنظیمات اعلان">
              <Form layout="vertical">
                <Form.Item name="email_alerts" valuePropName="checked">
                  <Switch checkedChildren="ایمیل" unCheckedChildren="غیرفعال" defaultChecked />
                </Form.Item>
                <Form.Item name="telegram_alerts" valuePropName="checked">
                  <Switch checkedChildren="تلگرام" unCheckedChildren="غیرفعال" defaultChecked />
                </Form.Item>
                <Form.Item name="webhook_alerts" valuePropName="checked">
                  <Switch checkedChildren="وب‌هوک" unCheckedChildren="غیرفعال" />
                </Form.Item>
              </Form>
            </Card>
          </TabPane>
        </Tabs>
      </Card>
    </div>
  );
};

export default Profile;