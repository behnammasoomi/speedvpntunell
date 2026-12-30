import React, { useState, useEffect } from 'react';
import { 
  Card, Form, Input, InputNumber, Select, Switch, Button, 
  Space, Tag, Spin, Modal, Alert, Divider, Tabs, Steps,
  Steps, List, Avatar, Badge, Popconfirm, Tooltip,
  Upload, Progress, Collapse, Descriptions, Grid, Row, Col
} from 'antd';
import {
  SettingOutlined, UserOutlined, LockOutlined, MobileOutlined,
  QrcodeOutlined, SaveOutlined, EditOutlined, ReloadOutlined,
  DeleteOutlined, EyeOutlined, EyeInvisibleOutlined,
  DownloadOutlined, UploadOutlined, KeyOutlined,
  BellOutlined, MailOutlined, GlobalOutlined,
  CodeOutlined, ShieldOutlined, CloudOutlined,
  LinkOutlined, DatabaseOutlined, SafetyOutlined,
  GithubOutlined
} from '@ant-design/icons';
import { useTranslation } from 'react-i18next';
import { 
  useSettings, useUpdateSettings, useUpdateXUISettings, 
  useTestXUIConnection, useUpdateTelegramSettings, useTestTelegram,
  useUpdateWebhookSettings, useTestWebhook, useUpdateLicense
} from '@hooks/useData';
import { type Settings, type XUISettings, type TelegramBotConfig, type WebhookConfig, type License } from '@types';
import styles from './Settings.module.css';

const { Item } = Menu;
const { TabPane } = Tabs;
const { Step } = Steps;
const { Panel } = Collapse;
const { Item: DescriptionsItem } = Descriptions;
const { Dragger } = Upload;

const SettingsPage: React.FC = () => {
  const { t } = useTranslation();
  const [activeTab, setActiveTab] = useState('general');
  const [form] = Form.useForm();
  const [xuiForm] = Form.useForm();
  const [telegramForm] = Form.useForm();
  const [webhookForm] = Form.useForm();
  const [licenseModalVisible, setLicenseModalVisible] = useState(false);
  const [licenseForm] = Form.useForm();
  const [backupPassword, setBackupPassword] = useState('');
  const [restoreFile, setRestoreFile] = useState<File | null>(null);
  const [testing, setTesting] = useState<string | null>(null);
  
  const { settings, loading, refetch } = useSettings();
  const [updateSettings] = useUpdateSettings();
  const [updateXUISettings] = useUpdateXUISettings();
  const [testXUI] = useTestXUIConnection();
  const [updateTelegramSettings] = useUpdateTelegramSettings();
  const [testTelegram] = useTestTelegram();
  const [updateWebhookSettings] = useUpdateWebhookSettings();
  const [testWebhook] = useTestWebhook;
  const [updateLicense] = useUpdateLicense;

  const tabs = [
    { key: 'general', label: 'عمومی', icon: <SettingOutlined /> },
    { key: 'xui', label: '۳x-ui', icon: <CodeOutlined /> },
    { key: 'telegram', label: 'تلگرام', icon: <MailOutlined /> },
    { key: 'webhook', label: 'وب‌هوک', icon: <GlobalOutlined /> },
    { key: 'security', label: 'امنیت', icon: <ShieldOutlined /> },
    { key: 'license', label: 'لایسنس', icon: <KeyOutlined /> },
    { key: 'backup', label: 'بکاپ', icon: <DatabaseOutlined /> },
    { key: 'advanced', label: 'پیشرفته', icon: <SafetyOutlined /> },
  ];

  const onGeneralSubmit = async (values: any) => {
    try {
      await updateSettings(values);
    } catch (e) {}
  };

  const onXUISubmit = async (values: any) => {
    try {
      await updateXUISettings(values);
    } catch (e) {}
  };

  const onTelegramSubmit = async (values: any) => {
    try {
      await updateTelegramSettings(values);
    } catch (e) {}
  };

  const onWebhookSubmit = async (values: any) => {
    try {
      await updateWebhookSettings(values);
    } catch (e) {}
  };

  const handleTestXUI = async () => {
    setTesting('xui');
    try {
      await testXUI(settings.xui_settings || {} as any);
    } catch (e) {}
    finally {
      setTesting(null);
    }
  };

  const handleTestTelegram = async () => {
    setTesting('telegram');
    try {
      await testTelegram(settings.telegram_bot?.chat_id || 0);
    } catch (e) {}
    finally {
      setTesting(null);
    }
  };

  const handleTestWebhook = async () => {
    setTesting('webhook');
    try {
      await testWebhook();
    } catch (e) {}
    finally {
      setTesting(null);
    }
  };

  const handleLicenseSubmit = async (values: any) => {
    try {
      await updateLicense(values.key);
      setLicenseModalVisible(false);
      refetch();
    } catch (e) {}
  };

  if (loading) return <Spin size="large" tip="در حال بارگذاری تنظیمات..." />;

  return (
    <div className={styles.settingsPage}>
      <div className={styles.pageHeader}>
        <h1>تنظیمات</h1>
        <p style={{ color: '#8c8c8c', margin: '4px 0 0' }}>پیکربندی پنل، ادغام‌ها، امنیت و بکاپ</p>
      </div>

      <Card className={styles.settingsCard}>
        <Tabs activeKey={activeTab} onChange={setActiveTab} tabBarExtraContent={<Space />}>
          {/* General Tab */}
          <TabPane tab="عمومی" key="general" icon={<SettingOutlined />}>
            <Form form={form} layout="vertical" onFinish={form.validateFields().then(values => { /* submit */ })} style={{ maxWidth: 720 }}>
              <Alert message="تنظیمات پایه پنل" type="info" style={{ marginBottom: 24 }} />
              
              <Form.Item name="panel_port" label="پورت پنل" rules={[{ required: true }]}>
                <InputNumber min={1} max={65535} style={{ width: 200 }} />
              </Form.Item>
              
              <Form.Item name="panel_path" label="مسیر پنل" rules={[{ required: true }]}>
                <Input placeholder="panel" style={{ width: 300 }} />
              </Form.Item>
              
              <Form.Item name="listen_addr" label="آدرس شنود">
                <Input placeholder="0.0.0.0" style={{ width: 300 }} />
              </Form.Item>
              
              <Form.Item name="agent_port" label="پورت ایجنت">
                <InputNumber min={1} max={65535} style={{ width: 200 }} />
              </Form.Item>
              
              <Form.Item name="public_ip" label="IP عمومی سرور ایران">
                <Input placeholder="185.100.200.50" style={{ width: 300 }} />
              </Form.Item>
              
              <Divider style={{ margin: '24px 0' }} />
              
              <Form.Item name="dry_run" valuePropName="checked">
                <Switch checkedChildren="حالت شبیه‌سازی (Dry-run)" unCheckedChildren="اجرای واقعی" />
              </Form.Item>
              
              <Form.Item name="frps_binary" label="مسیر باینری FRPS">
                <Input placeholder="/usr/local/bin/frps" style={{ width: '100%' }} />
              </Form.Item>
              
              <Form.Item name="frpc_binary" label="مسیر باینری FRPC">
                <Input placeholder="/usr/local/bin/frpc" style={{ width: '100%' }} />
              </Form.Item>
              
              <Form.Item name="xray_binary" label="مسیر باینری Xray">
                <Input placeholder="/usr/local/bin/xray" style={{ width: '100%' }} />
              </Form.Item>
              
              <Form.Item name="backhaul_binary" label="مسیر باینری Backhaul">
                <Input placeholder="/usr/local/bin/backhaul" style={{ width: '100%' }} />
              </Form.Item>
            </Form>
          </TabPane>

          {/* 3x-ui Tab */}
          <TabPane tab="۳x-ui" key="xui" icon={<CodeOutlined />}>
            <Form form={xuiForm} layout="vertical" onFinish={xuiForm.validateFields().then(values => {/* submit */})} style={{ maxWidth: 720 }}>
              <Alert message="تنظیمات اتصال به پنل ۳x-ui برای ساخت خودکار اینباند و کلاینت" type="info" style={{ marginBottom: 24 }} />
              
              <Form.Item name="enabled" valuePropName="checked">
                <Switch checkedChildren="فعال" unCheckedChildren="غیرفعال" />
              </Form.Item>
              
              <Form.Item name="url" label="آدرس پنل" rules={[{ required: true }]}>
                <Input placeholder="https://panel.example.com:2052/secret/" style={{ width: '100%' }} />
              </Form.Item>
              
              <Form.Item name="username" label="نام کاربری" rules={[{ required: true }]}>
                <Input placeholder="admin" style={{ width: '100%' }} />
              </Form.Item>
              
              <Form.Item name="password" label="رمز عبور" rules={[{ required: true }]}>
                <Input.Password style={{ width: '100%' }} />
              </Form.Item>
              
              <Form.Item name="web_base_path" label="مسیر پایه وب" rules={[{ required: true }]}>
                <Input placeholder="/secret/" style={{ width: '100%' }} />
              </Form.Item>
              
              <Form.Item name="inbound_id" label="ID اینباند پیش‌فرض">
                <InputNumber min={1} style={{ width: 200 }} />
              </Form.Item>
              
              <Form.Item name="protocol" label="پروتکل پیش‌فرض" initialValue="vless">
                <Select style={{ width: '100%' }}>
                  <Select.Option value="vless">VLESS</Select.Option>
                  <Select.Option value="vmess">VMess</Select.Option>
                  <Select.Option value="trojan">Trojan</Select.Option>
                  <Select.Option value="shadowsocks">Shadowsocks</Select.Option>
                </Select>
              </Form.Item>
              
              <Space style={{ marginTop: 16 }}>
                <Button type="primary" icon={<ReloadOutlined />} loading={testing === 'xui'} onClick={handleTestXUI}>
                  تست اتصال
                </Button>
                <Button type="primary" htmlType="submit">
                  <SaveOutlined /> ذخیره تنظیمات
                </Button>
              </Space>
            </Form>
          </TabPane>

          {/* Telegram Tab */}
          <TabPane tab="تلگرام" key="telegram" icon={<MailOutlined />}>
            <Form form={telegramForm} layout="vertical" onFinish={telegramForm.validateFields().then(values => {/* submit */})} style={{ maxWidth: 720 }}>
              <Alert message="ربات تلگرام برای اعلان‌ها، مدیریت اتوپایلوت و کنترل از راه دور" type="info" style={{ marginBottom: 24 }} />
              
              <Form.Item name="enabled" valuePropName="checked">
                <Switch checkedChildren="فعال" unCheckedChildren="غیرفعال" />
              </Form.Item>
              
              <Form.Item name="token" label="توکن ربات" rules={[{ required: true }]}>
                <Input.Password placeholder="123456789:ABCdefGhIJKlmNoPQRsTUVwxyZ" style={{ width: '100%' }} />
              </Form.Item>
              
              <Form.Item name="chat_id" label="چت آیدی ادمین" rules={[{ required: true }]}>
                <InputNumber style={{ width: '100%' }} />
              </Form.Item>
              
              <Form.Item name="admin_ids" label="آیدی‌های ادمین (کاما جدا شده)">
                <Input placeholder="123456789,987654321" style={{ width: '100%' }} />
              </Form.Item>
              
              <Form.Item name="webhook_url" label="آدرس وب‌هوک (اختیاری)">
                <Input placeholder="https://yourdomain.com/telegram-webhook" style={{ width: '100%' }} />
              </Form.Item>
              
              <Space style={{ marginTop: 16 }}>
                <Button type="primary" icon={<ReloadOutlined />} loading={testing === 'telegram'} onClick={handleTestTelegram}>
                  تست ربات
                </Button>
                <Button type="primary" htmlType="submit">
                  <SaveOutlined /> ذخیره تنظیمات
                </Button>
              </Space>
            </Form>
          </TabPane>

          {/* Webhook Tab */}
          <TabPane tab="وب‌هوک" key="webhook" icon={<GlobalOutlined />}>
            <Form form={webhookForm} layout="vertical" onFinish={webhookForm.validateFields().then(values => {/* submit */})} style={{ maxWidth: 720 }}>
              <Alert message="وب‌هوک‌ها برای دریافت رویدادها در سیستم‌های خارجی" type="info" style={{ marginBottom: 24 }} />
              
              <Form.Item name="enabled" valuePropName="checked">
                <Switch checkedChildren="فعال" unCheckedChildren="غیرفعال" />
              </Form.Item>
              
              <Form.Item name="url" label="آدرس وب‌هوک" rules={[{ required: true }]}>
                <Input placeholder="https://yourdomain.com/webhook" style={{ width: '100%' }} />
              </Form.Item>
              
              <Form.Item name="secret" label="کلید مخفی (HMAC)" rules={[{ required: true }]}>
                <Input.Password placeholder="کلید مخفی برای امضای درخواست‌ها" style={{ width: '100%' }} />
              </Form.Item>
              
              <Form.Item name="timeout_sec" label="تایم‌اوت (ثانیه)" initialValue={10}>
                <InputNumber min={5} max={60} style={{ width: 200 }} />
              </Form.Item>
              
              <Form.Item name="retries" label="تعداد تلاش مجدد" initialValue={3}>
                <InputNumber min={0} max={10} style={{ width: 200 }} />
              </Form.Item>
              
              <Form.Item name="events" label="رویدادها" noStyle>
                <Checkbox.Group options={[
                  { label: 'تغییر وضعیت تونل', value: 'tunnel.status_change' },
                  { label: 'تغییر وضعیت سرور', value: 'node.status_change' },
                  { label: 'تغییر حامل', value: 'carrier.switch' },
                  { label: 'عملیات اتوپایلوت', value: 'autopilot.action' },
                  { label: 'ایجاد مشتری', value: 'customer.created' },
                  { label: 'انقضای مشتری', value: 'customer.expired' },
                  { label: 'محدودیت ترافیک', value: 'customer.traffic_limit' },
                  { label: 'بکاپ ایجاد شد', value: 'backup.created' },
                  { label: 'بکاپ بازیابی شد', value: 'backup.restored' },
                  { label: 'انقضای لایسنس', value: 'license.expiring' },
                  { label: 'هشدار سلامت', value: 'health.alert' },
                ]} />
              </Form.Item>
              
              <Space style={{ marginTop: 16 }}>
                <Button type="primary" icon={<ReloadOutlined />} loading={testing === 'webhook'} onClick={handleTestWebhook}>
                  تست وب‌هوک
                </Button>
                <Button type="primary" htmlType="submit">
                  <SaveOutlined /> ذخیره تنظیمات
                </Button>
              </Space>
            </Form>
          </TabPane>

          {/* Security Tab */}
          <TabPane tab="امنیت" key="security" icon={<ShieldOutlined />}>
            <Space direction="vertical" size="large" style={{ width: '100%', maxWidth: 720 }}>
              <Card title="احراز هویت دو مرحله‌ای (\"2FA\")" icon={<MobileOutlined />}>
                <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', flexWrap: 'wrap', gap: 16 }}>
                  <div>
                    <h4>TOTP (Google Authenticator, Authy, ...)</h4>
                    <p style={{ color: '#8c8c8c', margin: 4px 0 0 }}>کد یکبار مصرف برای ورود به پنل</p>
                  </div>
                  <Button type="primary" icon={<QrcodeOutlined />}>تنظیم 2FA</Button>
                </div>
              </Card>
              
              <Card title="تغییر رمز عبور" icon={<LockOutlined />}>
                <Form layout="vertical" style={{ maxWidth: 400 }}>
                  <Form.Item name="old_password" label="رمز فعلی" rules={[{ required: true }]}>
                    <Input.Password />
                  </Form.Item>
                  <Form.Item name="new_password" label="رمز جدید" rules={[{ required: true, min: 10 }]}>
                    <Input.Password />
                  </Form.Item>
                  <Form.Item name="confirm_password" label="تایید رمز جدید" rules={[{ required: true }, ({ getFieldValue }) => ({ validator: (_, value) => getFieldValue('new_password') === value ? Promise.resolve() : Promise.reject(new Error('رمزها совпадают')) })]}>
                    <Input.Password />
                  </Form.Item>
                  <Button type="primary" htmlType="submit">تغییر رمز عبور</Button>
                </Form>
              </Card>
              
              <Card title="مدیریت نشست‌ها" icon={<SafetyOutlined />}>
                <Button danger>خروج از تمام دستگاه‌ها</Button>
              </Card>
            </Space>
          </TabPane>

          {/* License Tab */}
          <TabPane tab="لایسنس" key="license" icon={<KeyOutlined />}>
            <Card style={{ maxWidth: 720 }}>
              {settings.license?.is_valid ? (
                <div>
                  <Descriptions column={1} title="اطلاعات لایسنس">
                    <DescriptionsItem label="نوع">{settings.license.type === 'pro' ? 'Pro' : settings.license.type === 'trial' ? 'Trial' : 'Free'}</DescriptionsItem>
                    <DescriptionsItem label="صادر شده به">{settings.license.issued_to}</DescriptionsItem>
                    <DescriptionsItem label="حداکثر تونل">{settings.license.max_tunnels === 0 ? 'نامحدود' : settings.license.max_tunnels}</DescriptionsItem>
                    <DescriptionsItem label="حداکثر سرور">{settings.license.max_nodes === 0 ? 'نامحدود' : settings.license.max_nodes}</DescriptionsItem>
                    <DescriptionsItem label="انقضا">{settings.license.expires_at ? new Date(settings.license.expires_at).toLocaleDateString('fa-IR') : 'مدت‌العمر'}</DescriptionsItem>
                    <DescriptionsItem label="امکانات">
                      <Space direction="vertical" size="small">
                        {settings.license.features?.map((f, i) => <Tag key={i} color="blue">{f}</Tag>)}
                      </Space>
                    </DescriptionsItem>
                  </Descriptions>
                  {settings.license.type !== 'pro' && (
                    <Button type="primary" icon={<KeyOutlined />} style={{ marginTop: 16 }} onClick={() => setLicenseModalVisible(true)}>
                      ارتقا به Pro
                    </Button>
                  )}
                </div>
              ) : (
                <div style={{ textAlign: 'center', padding: 48 }}>
                  <KeyOutlined style={{ fontSize: 48, color: '#d9d9d9', marginBottom: 16 }} />
                  <h3>لایسنس فعال نیست</h3>
                  <p style={{ color: '#8c8c8c', margin: '8px 0 24px' }}>برای استفاده از امکانات Pro، لایسنس خود را وارد کنید</p>
                  <Button type="primary" icon={<KeyOutlined />} onClick={() => setLicenseModalVisible(true)}>
                    وارد کردن لایسنس
                  </Button>
                </div>
              )}
            </Card>
          </TabPane>

          {/* Backup Tab */}
          <TabPane tab="بکاپ" key="backup" icon={<DatabaseOutlined />}>
            <Space direction="vertical" size="large" style={{ width: '100%', maxWidth: 720 }}>
              <Card title="بکاپ رمزنگاری شده" icon={<DownloadOutlined />}>
                <Form layout="vertical" style={{ maxWidth: 400 }}>
                  <Form.Item name="password" label="رمز عبور بکاپ" rules={[{ required: true, min: 10 }]}>
                    <Input.Password />
                  </Form.Item>
                  <Button type="primary" icon={<DownloadOutlined />} htmlType="submit">
                    ایجاد بکاپ
                  </Button>
                </Form>
              </Card>
              
              <Card title="بازیابی بکاپ" icon={<UploadOutlined />}>
                <Dragger onChange={({ fileList }) => setRestoreFile(fileList[0]?.originFileObj as File)}>
                  <p className="ant-upload-drag-icon">
                    <UploadOutlined />
                  </p>
                  <p className="ant-upload-text">فایل بکاپ را اینجا بکشید یا کلیک کنید</p>
                  <p className="ant-upload-hint">فایل .svpnbk رمزنگاری شده</p>
                </Dragger>
                <Form layout="vertical" style={{ maxWidth: 400, marginTop: 16 }}>
                  <Form.Item name="password" label="رمز عبور بکاپ" rules={[{ required: true }]}>
                    <Input.Password />
                  </Form.Item>
                  <Button type="primary" icon={<UploadOutlined />} htmlType="submit" danger>
                    بازیابی بکاپ
                  </Button>
                </Form>
              </Card>
              
              <Card title="بکاپ‌های موجود" icon={<DatabaseOutlined />}>
                <List
                  dataSource={[]}
                  renderItem={() => <List.Item>هیچ بکاپی یافت نشد</List.Item>}
                />
              </Card>
            </Space>
          </TabPane>

          {/* Advanced Tab */}
          <TabPane tab="پیشرفته" key="advanced" icon={<SafetyOutlined />}>
            <Space direction="vertical" size="large" style={{ width: '100%', maxWidth: 720 }}>
              <Card title="حالت Dry-run" icon={<SafetyOutlined />}>
                <Switch checkedChildren="فعال (شبیه‌سازی)" unCheckedChildren="غیرفعال (اجرای واقعی)" defaultChecked={settings.dry_run} />
                <p style={{ color: '#8c8c8c', marginTop: 8 }}>در حالت Dry-run، دستورات تونل اجرا نمی‌شوند و فقط شبیه‌سازی می‌شوند.</p>
              </Card>
              
              <Card title="تنظیمات به‌روزرسانی" icon={<GithubOutlined />}>
                <Form layout="vertical">
                  <Form.Item name="update_channel" label="کانال آپدیت">
                    <Select style={{ width: 200 }}>
                      <Select.Option value="stable">Stable (پایدار)</Select.Option>
                      <Select.Option value="dev">Dev (توسعه)</Select.Option>
                    </Select>
                  </Form.Item>
                  <Button type="primary" htmlType="submit">بررسی آپدیت</Button>
                </Form>
              </Card>
              
              <Card title="بازنشانی پنل" icon={<DeleteOutlined />}>
                <Alert message="این عمل تمام تنظیمات، تونل‌ها و سرورها را حذف می‌کند و قابل بازگشت نیست." type="error" />
                <Button danger onClick={() => Modal.confirm({ title: 'تایید بازنشانی', content: 'آیا مطمئن هستید؟', onOk: () => {} })}>
                  بازنشانی کامل پنل
                </Button>
              </Card>
            </Space>
          </TabPane>
        </Tabs>
      </Card>

      {/* License Modal */}
      <Modal
        title="وارد کردن لایسنس"
        open={licenseModalVisible}
        onOk={() => licenseForm.validateFields().then(handleLicenseSubmit).catch(() => {})}
        onCancel={() => setLicenseModalVisible(false)}
        confirmLoading={false}
        width={520}
      >
        <Form form={licenseForm} layout="vertical">
          <Alert message="لایسنس Pro امکانات اتوپایلوت، کلاستر، تلگرام، مشتری‌ها و دانلود مستقیم را باز می‌کند." type="info" />
          <Form.Item name="key" label="کلید لایسنس" rules={[{ required: true }]}>
            <Input.TextArea rows={6} placeholder="کلید لایسنس خود را اینجا پیست کنید" />
          </Form.Item>
        </Form>
      </Modal>
    </div>
  );
};

export default SettingsPage;