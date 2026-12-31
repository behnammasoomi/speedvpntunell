import React, { useEffect, useState } from 'react';
import {
  Card, Form, Input, InputNumber, Select, Switch, Button, Space, Tag, Spin,
  Alert, Divider, Tabs, List, Upload, Checkbox, Descriptions, message,
} from 'antd';
import {
  SettingOutlined, LockOutlined, MobileOutlined, SaveOutlined,
  ReloadOutlined, DownloadOutlined, UploadOutlined, KeyOutlined,
  SafetyOutlined, CodeOutlined, DatabaseOutlined,
  GlobalOutlined, MailOutlined,
} from '@ant-design/icons';
import { useSettings, useUpdateSettings, useUpdateXUISettings, useTestXUIConnection, useUpdateTelegramSettings, useTestTelegram, useUpdateWebhookSettings, useTestWebhook } from '@hooks/useData';
import { authApi, settingsApi } from '@services/api';
import { useAuth } from '@hooks/useAuth';
import styles from './Settings.module.css';

const { Dragger } = Upload;

const SettingsPage: React.FC = () => {
  const [activeTab, setActiveTab] = useState('general');
  const [form] = Form.useForm();
  const [xuiForm] = Form.useForm();
  const [telegramForm] = Form.useForm();
  const [webhookForm] = Form.useForm();
  const [passwordForm] = Form.useForm();
  const [backupForm] = Form.useForm();
  const [restoreForm] = Form.useForm();
  const [testing, setTesting] = useState<string | null>(null);
  const [saving, setSaving] = useState<string | null>(null);
  const [backups, setBackups] = useState<string[]>([]);
  const [restoreFile, setRestoreFile] = useState<File | null>(null);

  const { settings, loading, refetch } = useSettings();
  const { execute: updateSettings } = useUpdateSettings();
  const { execute: updateXUISettings } = useUpdateXUISettings();
  const { execute: testXUI } = useTestXUIConnection();
  const { execute: updateTelegramSettings } = useUpdateTelegramSettings();
  const { execute: testTelegram } = useTestTelegram();
  const { execute: updateWebhookSettings } = useUpdateWebhookSettings();
  const { execute: testWebhook } = useTestWebhook();
  const { changePassword } = useAuth();

  useEffect(() => {
    if (!settings) return;
    form.setFieldsValue({
      panel_port: settings.panel_port,
      panel_path: settings.panel_path,
      listen_addr: settings.listen_addr,
      agent_port: settings.agent_port,
      public_ip: settings.public_ip,
      dry_run: settings.dry_run,
      frps_binary: settings.frps_binary,
      frpc_binary: settings.frpc_binary,
      xray_binary: settings.xray_binary,
      backhaul_binary: settings.backhaul_binary,
    });
    const xui = settings.xui_settings;
    xuiForm.setFieldsValue({
      enabled: xui?.enabled ?? false,
      url: xui?.url ?? '',
      username: xui?.username ?? '',
      password: xui?.password ?? '',
      web_base_path: xui?.web_base_path ?? '/',
      inbound_id: xui?.inbound_id ?? undefined,
      protocol: xui?.protocol ?? 'vless',
    });
    const tg = settings.telegram_bot;
    telegramForm.setFieldsValue({
      enabled: tg?.enabled ?? false,
      token: tg?.token ?? '',
      chat_id: tg?.chat_id ?? undefined,
      admin_ids: tg?.admin_ids?.length ? tg.admin_ids.join(',') : '',
      webhook_url: tg?.webhook_url ?? '',
    });
    const wh = settings.webhook_config;
    webhookForm.setFieldsValue({
      enabled: wh?.enabled ?? false,
      url: wh?.url ?? '',
      secret: wh?.secret ?? '',
      timeout_sec: wh?.timeout_sec ?? 10,
      retries: wh?.retries ?? 3,
      events: wh?.events ?? [],
    });
  }, [settings, form, xuiForm, telegramForm, webhookForm]);

  useEffect(() => {
    if (activeTab === 'backup') {
      settingsApi.listBackups()
        .then(res => setBackups(res.data.data || []))
        .catch(() => undefined);
    }
  }, [activeTab]);

  const runWith = async (key: string, fn: () => Promise<void>) => {
    setSaving(key);
    try {
      await fn();
      refetch();
    } catch {
      // error already shown by mutation hook / interceptor
    } finally {
      setSaving(null);
    }
  };

  const onGeneralSubmit = async (values: any) => {
    await runWith('general', async () => {
      await updateSettings(values);
    });
  };

  const onXUISubmit = async (values: any) => {
    await runWith('xui', async () => {
      await updateXUISettings(values);
    });
  };

  const onTelegramSubmit = async (values: any) => {
    const adminIds = typeof values.admin_ids === 'string'
      ? values.admin_ids.split(',').map((s: string) => Number(s.trim())).filter((n: number) => Number.isFinite(n) && n > 0)
      : [];
    await runWith('telegram', async () => {
      await updateTelegramSettings({
        enabled: values.enabled,
        token: values.token,
        chat_id: Number(values.chat_id),
        admin_ids: adminIds,
        webhook_url: values.webhook_url || '',
      });
    });
  };

  const onWebhookSubmit = async (values: any) => {
    await runWith('webhook', async () => {
      await updateWebhookSettings({
        enabled: values.enabled,
        url: values.url,
        secret: values.secret,
        events: values.events || [],
        timeout_sec: Number(values.timeout_sec ?? 10),
        retries: Number(values.retries ?? 3),
      });
    });
  };

  const handleTestXUI = async () => {
    try {
      const values = await xuiForm.validateFields();
      setTesting('xui');
      await testXUI(values);
    } catch {
      // validation or request error
    } finally {
      setTesting(null);
    }
  };

  const handleTestTelegram = async () => {
    try {
      const chatId = Number(telegramForm.getFieldValue('chat_id') || 0);
      if (!chatId) {
        message.warning('ابتدا چت آیدی را وارد کنید');
        return;
      }
      setTesting('telegram');
      await testTelegram(chatId);
    } catch {
      // handled
    } finally {
      setTesting(null);
    }
  };

  const handleTestWebhook = async () => {
    try {
      setTesting('webhook');
      await testWebhook();
    } catch {
      // handled
    } finally {
      setTesting(null);
    }
  };

  const onChangePassword = async (values: any) => {
    if (values.new_password !== values.confirm_password) {
      message.error('رمزهای جدید یکسان نیستند');
      return;
    }
    const ok = await changePassword(values.old_password, values.new_password);
    if (ok) {
      passwordForm.resetFields();
    }
  };

  const handleBackup = async (values: any) => {
    try {
      setSaving('backup');
      const res = await settingsApi.backup(values.password);
      message.success(`بکاپ ساخته شد: ${res.data.data?.file || ''}`);
      backupForm.resetFields();
      const list = await settingsApi.listBackups();
      setBackups(list.data.data || []);
    } catch (e: any) {
      message.error(e.response?.data?.message || e.message || 'خطا در ساخت بکاپ');
    } finally {
      setSaving(null);
    }
  };

  const handleRestore = async (values: any) => {
    try {
      setSaving('restore');
      await settingsApi.restore(values.file, values.password);
      message.success('بکاپ بازیابی شد');
      restoreForm.resetFields();
      setRestoreFile(null);
    } catch (e: any) {
      message.error(e.response?.data?.message || e.message || 'خطا در بازیابی بکاپ');
    } finally {
      setSaving(null);
    }
  };

  if (loading || !settings) {
    return (
      <div style={{ padding: 48, textAlign: 'center' }}>
        <Spin size="large" tip="در حال بارگذاری تنظیمات..." />
      </div>
    );
  }

  const tabs = [
    {
      key: 'general',
      label: <span><SettingOutlined /> عمومی</span>,
      children: (
        <Form form={form} layout="vertical" onFinish={onGeneralSubmit} style={{ maxWidth: 720 }}>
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
          <Button type="primary" htmlType="submit" icon={<SaveOutlined />} loading={saving === 'general'}>
            ذخیره تنظیمات
          </Button>
        </Form>
      ),
    },
    {
      key: 'xui',
      label: <span><CodeOutlined /> ۳x-ui</span>,
      children: (
        <Form form={xuiForm} layout="vertical" onFinish={onXUISubmit} style={{ maxWidth: 720 }}>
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
          <Space>
            <Button icon={<ReloadOutlined />} loading={testing === 'xui'} onClick={handleTestXUI}>
              تست اتصال
            </Button>
            <Button type="primary" htmlType="submit" icon={<SaveOutlined />} loading={saving === 'xui'}>
              ذخیره تنظیمات
            </Button>
          </Space>
        </Form>
      ),
    },
    {
      key: 'telegram',
      label: <span><MailOutlined /> تلگرام</span>,
      children: (
        <Form form={telegramForm} layout="vertical" onFinish={onTelegramSubmit} style={{ maxWidth: 720 }}>
          <Alert message="ربات تلگرام برای اعلان‌ها و کنترل از راه دور" type="info" style={{ marginBottom: 24 }} />
          <Form.Item name="enabled" valuePropName="checked">
            <Switch checkedChildren="فعال" unCheckedChildren="غیرفعال" />
          </Form.Item>
          <Form.Item name="token" label="توکن ربات" rules={[{ required: true }]}>
            <Input.Password placeholder="توکن ربات تلگرام" style={{ width: '100%' }} />
          </Form.Item>
          <Form.Item name="chat_id" label="چت آیدی ادمین" rules={[{ required: true }]}>
            <InputNumber style={{ width: '100%' }} />
          </Form.Item>
          <Form.Item name="admin_ids" label="آیدی‌های ادمین (با کاما جدا شود)">
            <Input placeholder="123456789,987654321" style={{ width: '100%' }} />
          </Form.Item>
          <Form.Item name="webhook_url" label="آدرس وب‌هوک (اختیاری)">
            <Input placeholder="https://yourdomain.com/telegram-webhook" style={{ width: '100%' }} />
          </Form.Item>
          <Space>
            <Button icon={<ReloadOutlined />} loading={testing === 'telegram'} onClick={handleTestTelegram}>
              تست ربات
            </Button>
            <Button type="primary" htmlType="submit" icon={<SaveOutlined />} loading={saving === 'telegram'}>
              ذخیره تنظیمات
            </Button>
          </Space>
        </Form>
      ),
    },
    {
      key: 'webhook',
      label: <span><GlobalOutlined /> وب‌هوک</span>,
      children: (
        <Form form={webhookForm} layout="vertical" onFinish={onWebhookSubmit} style={{ maxWidth: 720 }}>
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
          <Form.Item name="events" label="رویدادها">
            <Checkbox.Group
              options={[
                { label: 'تغییر وضعیت تونل', value: 'tunnel.status_change' },
                { label: 'تغییر وضعیت سرور', value: 'node.status_change' },
                { label: 'تغییر حامل', value: 'carrier.switch' },
                { label: 'عملیات اتوپایلوت', value: 'autopilot.action' },
                { label: 'ایجاد مشتری', value: 'customer.created' },
                { label: 'انقضای مشتری', value: 'customer.expired' },
                { label: 'محدودیت ترافیک', value: 'customer.traffic_limit' },
                { label: 'بکاپ ایجاد شد', value: 'backup.created' },
                { label: 'بکاپ بازیابی شد', value: 'backup.restored' },
                { label: 'هشدار سلامت', value: 'health.alert' },
              ]}
            />
          </Form.Item>
          <Space>
            <Button icon={<ReloadOutlined />} loading={testing === 'webhook'} onClick={handleTestWebhook}>
              تست وب‌هوک
            </Button>
            <Button type="primary" htmlType="submit" icon={<SaveOutlined />} loading={saving === 'webhook'}>
              ذخیره تنظیمات
            </Button>
          </Space>
        </Form>
      ),
    },
    {
      key: 'security',
      label: <span><SafetyOutlined /> امنیت</span>,
      children: (
        <Space direction="vertical" size="large" style={{ width: '100%', maxWidth: 720 }}>
          <Card title={<span><MobileOutlined /> احراز هویت دو مرحله‌ای (2FA)</span>}>
            <Space style={{ width: '100%', justifyContent: 'space-between' }}>
              <div>
                <h4 style={{ margin: 0 }}>TOTP (Google Authenticator, Authy, ...)</h4>
                <p style={{ color: '#8c8c8c', margin: '4px 0 0' }}>کد یکبار مصرف برای ورود به پنل</p>
              </div>
              <Button
                type="primary"
                icon={<MobileOutlined />}
                onClick={() => {
                  authApi.setupTOTP()
                    .then(() => message.info('برای فعال‌سازی کامل 2FA از بخش امنیت پنل استفاده کنید'))
                    .catch(() => undefined);
                }}
              >
                تنظیم 2FA
              </Button>
            </Space>
          </Card>
          <Card title={<span><LockOutlined /> تغییر رمز عبور</span>}>
            <Form form={passwordForm} layout="vertical" onFinish={onChangePassword} style={{ maxWidth: 400 }}>
              <Form.Item name="old_password" label="رمز فعلی" rules={[{ required: true }]}>
                <Input.Password />
              </Form.Item>
              <Form.Item name="new_password" label="رمز جدید" rules={[{ required: true, min: 10 }]}>
                <Input.Password />
              </Form.Item>
              <Form.Item name="confirm_password" label="تایید رمز جدید" rules={[{ required: true }]}>
                <Input.Password />
              </Form.Item>
              <Button type="primary" htmlType="submit">تغییر رمز عبور</Button>
            </Form>
          </Card>
        </Space>
      ),
    },
    {
      key: 'backup',
      label: <span><DatabaseOutlined /> بکاپ</span>,
      children: (
        <Space direction="vertical" size="large" style={{ width: '100%', maxWidth: 720 }}>
          <Card title={<span><DownloadOutlined /> بکاپ رمزنگاری شده</span>}>
            <Form form={backupForm} layout="vertical" onFinish={handleBackup} style={{ maxWidth: 400 }}>
              <Form.Item name="password" label="رمز عبور بکاپ" rules={[{ required: true, min: 10 }]}>
                <Input.Password />
              </Form.Item>
              <Button type="primary" icon={<DownloadOutlined />} htmlType="submit" loading={saving === 'backup'}>
                ایجاد بکاپ
              </Button>
            </Form>
          </Card>
          <Card title={<span><UploadOutlined /> بازیابی بکاپ</span>}>
            <Dragger
              beforeUpload={file => { setRestoreFile(file); return false; }}
              onRemove={() => setRestoreFile(null)}
              maxCount={1}
            >
              <p className="ant-upload-drag-icon"><UploadOutlined /></p>
              <p className="ant-upload-text">فایل بکاپ را اینجا بکشید یا کلیک کنید</p>
              <p className="ant-upload-hint">فایل .svpnbk رمزنگاری شده</p>
            </Dragger>
            {restoreFile && (
              <Form form={restoreForm} layout="vertical" onFinish={handleRestore} style={{ maxWidth: 400, marginTop: 16 }}>
                <Form.Item name="file" label="مسیر فایل روی سرور" rules={[{ required: true }]} initialValue={restoreFile.name}>
                  <Input />
                </Form.Item>
                <Form.Item name="password" label="رمز عبور بکاپ" rules={[{ required: true }]}>
                  <Input.Password />
                </Form.Item>
                <Button type="primary" icon={<UploadOutlined />} htmlType="submit" danger loading={saving === 'restore'}>
                  بازیابی بکاپ
                </Button>
              </Form>
            )}
          </Card>
          <Card title={<span><DatabaseOutlined /> بکاپ‌های موجود</span>}>
            <List
              dataSource={backups}
              locale={{ emptyText: 'هیچ بکاپی یافت نشد' }}
              renderItem={item => <List.Item>{item}</List.Item>}
            />
          </Card>
        </Space>
      ),
    },
    {
      key: 'advanced',
      label: <span><SafetyOutlined /> پیشرفته</span>,
      children: (
        <Space direction="vertical" size="large" style={{ width: '100%', maxWidth: 720 }}>
          <Card title={<span><KeyOutlined /> لایسنس</span>}>
            <Alert
              type="success"
              showIcon
              message="نسخه کامل — بدون محدودیت"
              description="تمام امکانات پنل (تونل‌ها، کلاسترها، اتوپایلوت، ۳x-ui و مشتریان) به‌صورت نامحدود و بدون نیاز به لایسنس فعال هستند."
            />
          </Card>
          <Card title={<span><SafetyOutlined /> وضعیت فعلی</span>}>
            <Descriptions column={1} size="small">
              <Descriptions.Item label="نقش پنل">{settings.role}</Descriptions.Item>
              <Descriptions.Item label="حالت Dry-run">
                <Tag color={settings.dry_run ? 'warning' : 'success'}>{settings.dry_run ? 'فعال' : 'غیرفعال'}</Tag>
              </Descriptions.Item>
              <Descriptions.Item label="2FA">
                <Tag color={settings.totp_enabled ? 'success' : 'default'}>{settings.totp_enabled ? 'فعال' : 'غیرفعال'}</Tag>
              </Descriptions.Item>
            </Descriptions>
          </Card>
        </Space>
      ),
    },
  ];

  return (
    <div className={styles.settingsPage}>
      <div className={styles.pageHeader}>
        <h1>تنظیمات</h1>
        <p style={{ color: '#8c8c8c', margin: '4px 0 0' }}>پیکربندی پنل، ادغام‌ها، امنیت و بکاپ</p>
      </div>
      <Card className={styles.settingsCard}>
        <Tabs activeKey={activeTab} onChange={setActiveTab} items={tabs} />
      </Card>
    </div>
  );
};

export default SettingsPage;
